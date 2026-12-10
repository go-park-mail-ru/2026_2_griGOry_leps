package delivery

//easyjson:json
type loginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

//easyjson:json
type statusResponse struct {
	Status string `json:"status"`
}
