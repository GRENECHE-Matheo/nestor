package types

type (
	AppChangePlan struct {
		Name             string   `json:"name"`
		Revision         string   `json:"revision"`
		Services         []string `json:"services"`
		Containers       []string `json:"containers"`
		Volumes          []string `json:"volumes"`
		External         bool     `json:"external"`
		Archived         bool     `json:"archived"`
		RetainContainers bool     `json:"retainContainers"`
		CanErase         bool     `json:"canErase"`
	}

	AppChange struct {
		Action       string `json:"action" enum:"keep,erase,restore"`
		Revision     string `json:"revision" minLength:"64" maxLength:"64"`
		Confirmation string `json:"confirmation,omitempty"`
	}
)
