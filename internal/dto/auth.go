package dto

type RegisterRequest struct {
	Phone       string `json:"phone" binding:"required,len=11,numeric"`
	SMSCode     string `json:"sms_code" binding:"required,len=6"`
	Password    string `json:"password" binding:"required,min=8,max=72"`
	DisplayName string `json:"display_name" binding:"required,max=72"`
}

type LoginRequest struct {
	Account  string `json:"account" binding:"required,max=72"`
	Password string `json:"password" binding:"required,max=72"`
}

type ForgotPasswordRequest struct {
	Email       string `json:"email" binding:"required,email"`
	NewPassword string `json:"new_password" binding:"required,min=8,max=72"`
}

type SendSMSCodeRequest struct {
	Phone string `json:"phone" binding:"required,min=11,max=11,numeric"`
}

type SendLoginCodeRequest struct {
	Account string `json:"account" binding:"required,max=72"`
}

type PhoneLoginRequest struct {
	Phone string `json:"phone" binding:"required,len=11,numeric"`
	Code  string `json:"code" binding:"required,len=6"`
}

type ResetPasswordByPhoneRequest struct {
	Phone       string `json:"phone" binding:"required,min=11,max=11,numeric"`
	Code        string `json:"code" binding:"required,len=6"`
	NewPassword string `json:"new_password" binding:"required,min=8,max=72"`
}

type DevResetPasswordRequest struct {
	AccountType string `json:"account_type" binding:"required,oneof=user admin"`
	Account     string `json:"account" binding:"required,max=72"`
	NewPassword string `json:"new_password" binding:"required,min=6,max=72"`
}

type BindPhoneRequest struct {
	Phone string `json:"phone" binding:"required,min=11,max=11,numeric"`
	Code  string `json:"code" binding:"required,len=6"`
}

type SendEmailCodeRequest struct {
	Email string `json:"email" binding:"required,email"`
}

type BindEmailRequest struct {
	Email string `json:"email" binding:"required,email"`
	Code  string `json:"code" binding:"required,len=6"`
}

type AdminLoginRequest struct {
	Username string `json:"username" binding:"required,max=72"`
	Password string `json:"password" binding:"required,max=72"`
}
