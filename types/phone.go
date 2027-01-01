package types

import "time"

type (
	// Phone is a phone whose Nestor app is linked to an account.
	Phone struct {
		LinkedAt time.Time  `json:"linkedAt" doc:"When the phone was linked"`
		SeenAt   *time.Time `json:"seenAt,omitempty" doc:"Last time the phone asked something, within five minutes"`
		ID       string     `json:"id" doc:"Identifier of the phone"`
		Name     string     `json:"name" doc:"Name the phone gave"`
	}

	PhoneList struct {
		Phones []Phone `json:"phones"`
	}

	// PhoneLinkInput is what the Nestor app of a phone sends to link it, with a one-time code.
	PhoneLinkInput struct {
		Code string `json:"code" minLength:"8" maxLength:"16" doc:"One-time code shown by Nestor"`
		Name string `json:"name" minLength:"1" maxLength:"60" doc:"Name of the phone" unorm:"nfc" trim:"true"`
	}

	// PhoneLink is the key the phone keeps; it is given once.
	PhoneLink struct {
		ID  string `json:"id" doc:"Identifier of the phone"`
		Key string `json:"key" doc:"Secret key of the phone, given once"`
	}

	// PhoneAccess is what a linked phone learns about itself.
	PhoneAccess struct {
		Home        *HomeBoard `json:"home,omitempty" doc:"How the owner arranged the apps of the home page"`
		Name        string     `json:"name" doc:"Name of the phone"`
		Owner       string     `json:"owner" doc:"Name of the person the phone is linked to"`
		Permissions []string   `json:"permissions" doc:"What the phone may do right now, never more than its owner"`
	}
)
