package types

import "time"

type (
	// RemoteAccess is how the user's own devices reach Nestor away from home, through their private network.
	RemoteAccess struct {
		State     string     `json:"state" enum:"off,starting,signIn,approval,https,certificate,ready,failed" doc:"What is done, or left to do"`
		ActionURL string     `json:"actionUrl,omitempty" doc:"Page of the private network where the user has something to accept"`
		Address   string     `json:"address,omitempty" doc:"Private address of Nestor"`
		Account   string     `json:"account,omitempty" doc:"Account the server belongs to on the private network"`
		ExpiresAt *time.Time `json:"expiresAt,omitempty" doc:"When someone has to sign in again; absent when never"`
		Problem   string     `json:"problem,omitempty" doc:"What went wrong, in the words of the private network"`
		// Devices are the other devices of the same person.
		Devices []RemoteDevice `json:"devices"`
		Linked  bool           `json:"linked" doc:"Whether the server already joined the private network once, and still knows its place there"`
		Apps    bool           `json:"apps" doc:"Whether the apps answer on the private address too"`
		// AppsBlocked is true when Nestor itself cannot reach the apps of the server, for example behind a firewall.
		AppsBlocked bool `json:"appsBlocked"`
	}

	RemoteDevice struct {
		LastSeen *time.Time `json:"lastSeen,omitempty"`
		Name     string     `json:"name"`
		OS       string     `json:"os"`
		Online   bool       `json:"online"`
	}

	RemoteAccessInput struct {
		Apps bool `json:"apps" doc:"Whether the apps answer on the private address too"`
	}
)
