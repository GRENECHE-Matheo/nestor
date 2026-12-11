package types

type (
	AssistantOptions struct {
		Provider string `json:"provider,omitempty"`
		Mistral  bool   `json:"mistral"`
		Local    bool   `json:"local"`
	}
	AssistantTurn struct {
		Question string `json:"question" minLength:"1" maxLength:"240"`
		Reply    string `json:"reply" minLength:"1" maxLength:"600"`
	}
	AssistantQuestion struct {
		Mode       string          `json:"mode" enum:"local,api,mistral"`
		Question   string          `json:"question" minLength:"1" maxLength:"240"`
		MistralKey string          `json:"mistralKey,omitempty" writeOnly:"true"`
		Previous   []AssistantTurn `json:"previous" maxItems:"2"`
	}
	AssistantReply struct {
		Reply string `json:"reply"`
	}
)
