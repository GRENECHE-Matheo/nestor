package types

type (
	ForgeSetup struct {
		Host    string `json:"host" maxLength:"64"`
		Address string `json:"address,omitempty" maxLength:"270"`
		HTTPS   bool   `json:"https,omitempty"`
	}
	ForgeCreate struct {
		Name   string `json:"name" minLength:"1" maxLength:"64"`
		Public bool   `json:"public,omitempty"`
	}
	ForgeRepo struct {
		Name    string `json:"name"`
		URL     string `json:"url"`
		Private bool   `json:"private"`
	}
	ForgeStatus struct {
		WebProxy string      `json:"webProxy,omitempty"`
		Address  string      `json:"address,omitempty"`
		Local    string      `json:"local,omitempty"`
		Job      string      `json:"job,omitempty"`
		Projects []ForgeRepo `json:"projects"`
		HTTPS    bool        `json:"https"`
	}
)
