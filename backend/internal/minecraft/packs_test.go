package minecraft

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReachableFromInternet(t *testing.T) {
	require.False(t, reachableFromInternet("http://192.168.1.14:3553"))
	require.False(t, reachableFromInternet("http://localhost:3552"))
	require.False(t, reachableFromInternet("http://nas.local:3552"))
	require.True(t, reachableFromInternet("https://nestor.example.com"))
	require.True(t, reachableFromInternet("http://203.0.113.5:3553"))
	require.False(t, reachableFromInternet(""))
}

func TestOpenPackOnlyServesPacks(t *testing.T) {
	for _, name := range []string{"../arcane.db", "pack.zip", "8e2bb37266c6.json", "8e2bb37266c6-0123456789ab.zip.json", "/etc/passwd"} {
		_, _, err := OpenPack(name)
		require.ErrorIs(t, err, errPackNotFound, name)
	}
	// A well-formed name that Nestor does not keep is not found either.
	_, _, err := OpenPack("8e2bb37266c6-0123456789ab.zip")
	require.ErrorIs(t, err, errPackNotFound)
}

func writeZip(t *testing.T, path string, names ...string) {
	t.Helper()
	file, err := os.Create(path)
	require.NoError(t, err)
	archive := zip.NewWriter(file)
	for _, name := range names {
		entry, createErr := archive.Create(name)
		require.NoError(t, createErr)
		_, writeErr := entry.Write([]byte("{}"))
		require.NoError(t, writeErr)
	}
	require.NoError(t, archive.Close())
	require.NoError(t, file.Close())
}

func TestIsResourcePack(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.zip")
	writeZip(t, good, "pack.mcmeta", "assets/minecraft/textures/block/stone.png")
	require.True(t, isResourcePack(good))

	nested := filepath.Join(dir, "nested.zip")
	writeZip(t, nested, "MyPack/pack.mcmeta")
	require.False(t, isResourcePack(nested))

	notZip := filepath.Join(dir, "not.zip")
	require.NoError(t, os.WriteFile(notZip, []byte("hello"), 0o600))
	require.False(t, isResourcePack(notZip))
}

func TestPackName(t *testing.T) {
	require.Equal(t, "Faithful 32x.zip", packName("Faithful 32x.zip"))
	require.Equal(t, "Faithful.zip", packName("C:/Users/x/Faithful.zip"))
	require.Equal(t, "Faithful.zip", packName("folder\x5cFaithful.zip"))
	require.Equal(t, "pack.zip", packName(""))
}
