package sharing

import (
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"uuid"

	"golang.org/x/text/unicode/norm"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/types/v3"
)

const (
	minPassword = 10
	maxPassword = 100
	maxFolder   = 1000
	// maxShareName is also in the rule for share names below.
	maxShareName = 40
)

var (
	// shareName is a name that Windows, macOS and the settings file of the server all take as it is.
	shareName = regexp.MustCompile(`^[\p{L}\p{N}](?:[\p{L}\p{N} ._'’&()-]{0,38}[\p{L}\p{N})])?$`)
	// reservedShares mean something else to the server.
	reservedShares = []string{"global", "globals", "homes", "printers"}
	personName     = regexp.MustCompile(`^[a-z](?:[a-z0-9-]{0,29}[a-z0-9])?$`)
	reservedPeople = []string{"root", "nobody"}

	errShareName  = invalid("a share needs a name of 40 letters, numbers and spaces at most")
	errShareTwice = invalid("two shares cannot have the same name")
	errPersonName = invalid("a name to sign in is made of small letters without accents, numbers and dashes")
	errTwice      = invalid("two people cannot have the same name")
	errPassword   = invalid("a password needs 10 to 100 characters")
	errUnknown    = invalid("a share names someone who is not in the list")
	errFolder     = invalid("this is not a folder of the server")
	errRefused    = invalid("this folder belongs to the server, to Nestor or to the settings of an app: choose one inside it, or another one")
	errGone       = common.Classify(common.ErrNotFound, errors.New("this folder is not on the server"))
)

func invalid(text string) error { return common.Classify(common.ErrValidation, errors.New(text)) }

// checkFolder accepts the absolute paths that need no care in the project's file.
func checkFolder(folder string) error {
	if !path.IsAbs(folder) || path.Clean(folder) != folder || len(folder) > maxFolder || !utf8.ValidString(folder) ||
		strings.ContainsFunc(folder, func(r rune) bool { return r == '$' || unicode.IsControl(r) }) {
		return errFolder
	}
	return nil
}

func checkPassword(password string) error {
	if length := utf8.RuneCountInString(password); length < minPassword || length > maxPassword || strings.ContainsFunc(password, unicode.IsControl) {
		return errPassword
	}
	return nil
}

// with returns the shares after a change. Passwords that are not given stay the same, and a new folder never takes the
// place of one that was made before.
func (s setup) with(in types.FileSharingInput, made []string) (setup, error) {
	next := setup{port: s.port, Revision: uuid.New().String(), People: make([]person, 0, len(in.People)), Shares: make([]share, 0, len(in.Shares))}
	lastID := firstID - 1
	for _, someone := range s.People {
		lastID = max(lastID, someone.ID)
	}
	for _, wanted := range in.People {
		if !personName.MatchString(wanted.Name) || slices.Contains(reservedPeople, wanted.Name) {
			return setup{}, errPersonName
		}
		if next.knows(wanted.Name) {
			return setup{}, errTwice
		}
		at := slices.IndexFunc(s.People, func(known person) bool { return known.Name == wanted.Name })
		var someone person
		if at >= 0 {
			someone = s.People[at]
		} else {
			lastID++
			someone = person{Name: wanted.Name, ID: lastID}
		}
		if at < 0 || wanted.Password != "" {
			if err := checkPassword(wanted.Password); err != nil {
				return setup{}, err
			}
			someone.hash = hashPassword(wanted.Password)
		}
		next.People = append(next.People, someone)
	}
	made = slices.Clone(made)
	for _, wanted := range in.Shares {
		made = append(made, strings.TrimPrefix(wanted.Folder, ownFolders))
	}
	for _, wanted := range in.Shares {
		if wanted.Folder == "" {
			folder := newFolder(norm.NFC.String(strings.TrimSpace(wanted.Name)), made)
			made = append(made, folder)
			wanted.Folder = ownFolders + folder
		}
		shared, err := next.share(wanted)
		if err != nil {
			return setup{}, err
		}
		next.Shares = append(next.Shares, shared)
	}
	return next, nil
}

func (s setup) knows(name string) bool {
	return slices.ContainsFunc(s.People, func(known person) bool { return known.Name == name })
}

// newFolder names a folder after its share, with a number when there is already one of that name.
func newFolder(name string, made []string) string {
	folder := name
	for number := 2; slices.ContainsFunc(made, func(other string) bool { return strings.EqualFold(norm.NFC.String(other), folder) }); number++ {
		end := " " + strconv.Itoa(number)
		start := []rune(name)
		folder = strings.TrimSpace(string(start[:min(len(start), maxShareName-len(end))])) + end
	}
	return folder
}

func (s setup) share(wanted types.FileShare) (share, error) {
	name := norm.NFC.String(strings.TrimSpace(wanted.Name))
	// The server does not look at the spaces of the names it keeps for itself.
	if !shareName.MatchString(name) || slices.Contains(reservedShares, strings.ToLower(strings.ReplaceAll(name, " ", ""))) {
		return share{}, errShareName
	}
	if slices.ContainsFunc(s.Shares, func(other share) bool { return strings.EqualFold(other.Name, name) }) {
		return share{}, errShareTwice
	}
	if made, own := strings.CutPrefix(wanted.Folder, ownFolders); own {
		if !shareName.MatchString(made) {
			return share{}, errFolder
		}
	} else if err := checkFolder(wanted.Folder); err != nil {
		return share{}, err
	}
	shared := share{Name: name, Folder: wanted.Folder, Writers: []string{}, Readers: []string{}}
	for _, writer := range wanted.Writers {
		if !slices.Contains(shared.Writers, writer) {
			shared.Writers = append(shared.Writers, writer)
		}
	}
	for _, reader := range wanted.Readers {
		if !slices.Contains(shared.Writers, reader) && !slices.Contains(shared.Readers, reader) {
			shared.Readers = append(shared.Readers, reader)
		}
	}
	for _, someone := range slices.Concat(shared.Writers, shared.Readers) {
		if !s.knows(someone) {
			return share{}, errUnknown
		}
	}
	return shared, nil
}
