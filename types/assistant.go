package types

type (
	AssistantOptions struct {
		Provider string `json:"provider,omitempty"`
		Personal bool   `json:"personal"`
		Mistral  bool   `json:"mistral"`
		Local    bool   `json:"local"`
	}
	AssistantTurn struct {
		Question string `json:"question" minLength:"1" maxLength:"240"`
		Reply    string `json:"reply" minLength:"1" maxLength:"600"`
	}
	AssistantQuestion struct {
		Mode        string          `json:"mode" enum:"local,api,mistral,openai,anthropic,gemini"`
		Question    string          `json:"question" minLength:"1" maxLength:"240"`
		Model       string          `json:"model,omitempty" maxLength:"128"`
		PersonalKey string          `json:"personalKey,omitempty" writeOnly:"true"`
		MistralKey  string          `json:"mistralKey,omitempty" writeOnly:"true"`
		Previous    []AssistantTurn `json:"previous" maxItems:"10"`
	}
	AssistantCatalog struct {
		Mode        string `json:"mode" enum:"mistral,openai,anthropic,gemini"`
		PersonalKey string `json:"personalKey" writeOnly:"true"`
	}
	AssistantModels struct {
		Models []string `json:"models"`
	}
	AssistantReply struct {
		Reply string `json:"reply"`
	}
)
