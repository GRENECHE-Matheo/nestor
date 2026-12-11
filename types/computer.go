package types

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
		Online *bool `json:"online,omitempty" doc:"Whether it answers on the network; absent when it has no address"`
		Computer
	}

	ComputerList struct {
		Computers []ComputerState `json:"computers"`
	}

	// NetworkDevice is a device found on the home network, to add as a PC.
	NetworkDevice struct {
		IP     string `json:"ip" doc:"IP address"`
		MAC    string `json:"mac" doc:"Address of its network card"`
		Name   string `json:"name,omitempty" doc:"Name it gave, or the home router gave"`
		Router bool   `json:"router,omitempty" doc:"Whether it is the home router"`
		Known  bool   `json:"known" doc:"Whether it is already in the list"`
	}

	NetworkDeviceList struct {
		Devices []NetworkDevice `json:"devices"`
	}
)
