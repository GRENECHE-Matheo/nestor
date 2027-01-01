package types

import "time"

type (
	// Computer is a PC of the home network that Nestor can wake up (« Mes PC »).
	Computer struct {
		ID      string `json:"id" doc:"Stable identifier"`
		Name    string `json:"name" doc:"Name shown in Nestor"`
		MAC     string `json:"mac" doc:"Address of its network card, used to wake it, such as AA:BB:CC:DD:EE:FF"`
		Address string `json:"address,omitempty" doc:"IP address or host name, used to tell whether it is on"`
	}

	ComputerInput struct {
		Name    string `json:"name" minLength:"1" maxLength:"60" doc:"Name shown in Nestor"`
		MAC     string `json:"mac" minLength:"12" maxLength:"17" doc:"Address of its network card, such as AA:BB:CC:DD:EE:FF"`
		Address string `json:"address,omitempty" maxLength:"253" doc:"IP address or host name, used to tell whether it is on"`
	}

	ComputerState struct {
		Online *bool          `json:"online,omitempty" doc:"Whether it answers on the network; absent when it has no address"`
		Agent  *ComputerAgent `json:"agent,omitempty" doc:"The Nestor app installed on this PC, when one is linked"`
		Computer
	}

	// ComputerAgent is the Nestor desktop app installed on a PC: it lets Nestor turn the PC off, restart it or put it
	// to sleep.
	ComputerAgent struct {
		SeenAt    *time.Time `json:"seenAt,omitempty" doc:"Last time the app checked in"`
		OS        string     `json:"os,omitempty" doc:"Operating system of the PC"`
		Version   string     `json:"version,omitempty" doc:"Version of the app"`
		Connected bool       `json:"connected" doc:"Whether the app checked in during the last minute or so"`
		Restart   bool       `json:"restart" doc:"Whether the app is recent enough to restart the PC"`
	}

	// LinkCode is a one-time code that links the Nestor app of a PC to « Mes PC », or a phone to an account.
	LinkCode struct {
		ExpiresAt time.Time `json:"expiresAt" doc:"When the code stops working"`
		Code      string    `json:"code" doc:"One-time code, given to the app"`
	}

	// ComputerAgentLinkInput is what the Nestor app of a PC sends to link it, with a one-time code.
	ComputerAgentLinkInput struct {
		Code    string `json:"code" minLength:"8" maxLength:"16" doc:"One-time code from « Mes PC »"`
		Name    string `json:"name" minLength:"1" maxLength:"60" doc:"Name of the PC"`
		MAC     string `json:"mac" minLength:"12" maxLength:"17" doc:"Address of its network card"`
		Address string `json:"address,omitempty" maxLength:"253" doc:"Its IP address on the home network"`
		OS      string `json:"os,omitempty" maxLength:"32" doc:"Operating system"`
		Version string `json:"version,omitempty" maxLength:"32" doc:"Version of the app"`
	}

	// ComputerAgentLink is the key the app keeps to check in; it is given once.
	ComputerAgentLink struct {
		ComputerID string `json:"computerId" doc:"The PC in « Mes PC »"`
		Key        string `json:"key" doc:"Secret key of the app, given once"`
	}

	// ComputerAgentReport is what the app tells each time it checks in.
	ComputerAgentReport struct {
		Address string `json:"address,omitempty" maxLength:"253" doc:"Its IP address on the home network"`
		MAC     string `json:"mac,omitempty" maxLength:"17" doc:"Address of its physical network card"`
		OS      string `json:"os,omitempty" maxLength:"32" doc:"Operating system"`
		Version string `json:"version,omitempty" maxLength:"32" doc:"Version of the app"`
	}

	// ComputerOrder is what Nestor asks the app of a PC: turn the PC off, or put it to sleep.
	ComputerOrder struct {
		Order string `json:"order" enum:",shutdown,restart,sleep" doc:"shutdown, restart, sleep, or empty when there is nothing to do"`
	}

	ComputerOrderInput struct {
		Order string `json:"order" enum:"shutdown,restart,sleep" doc:"shutdown, restart or sleep"`
	}

	ComputerList struct {
		Computers []ComputerState `json:"computers"`
	}

	// NetworkDevice is a device found on the home network, to add as a PC.
	NetworkDevice struct {
		IP     string `json:"ip" doc:"IP address"`
		MAC    string `json:"mac" doc:"Address of its network card"`
		Name   string `json:"name,omitempty" doc:"Name it gave, or the home router gave"`
		Vendor string `json:"vendor,omitempty" doc:"Maker of its network card, such as MSI"`
		Kind   string `json:"kind,omitempty" enum:"router,server,computer,laptop,phone,tablet,console,tv,printer,speaker,camera,smart" doc:"What it seems to be; absent when unknown"`
		Router bool   `json:"router,omitempty" doc:"Whether it is the home router"`
		Self   bool   `json:"self,omitempty" doc:"Whether it is the server Nestor runs on"`
		Known  bool   `json:"known" doc:"Whether it is already in the list"`
	}

	NetworkDeviceList struct {
		Devices []NetworkDevice `json:"devices"`
	}
)
