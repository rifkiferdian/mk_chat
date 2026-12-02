package auth

type LoginRequest struct {
	Identity string `json:"identity" form:"identity" binding:"required,max=190"`
	Password string `json:"password" form:"password" binding:"required,max=1024"`
}

type LoginResponse struct {
	User        User   `json:"user"`
	AccessToken string `json:"access_token,omitempty"`
	TokenType   string `json:"token_type,omitempty"`
	ExpiresIn   int64  `json:"expires_in"`
}

type MeResponse struct {
	User User `json:"user"`
}
