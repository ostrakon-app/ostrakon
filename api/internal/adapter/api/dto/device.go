package dto

import "time"

// DeviceCodeResponse is what the CLI gets to start a device login (RFC 8628).
type DeviceCodeResponse struct {
	DeviceCode              string `json:"device_code" example:"mHk3dB0pQ1..."`
	UserCode                string `json:"user_code" example:"WDJB-MJHT"`
	VerificationURI         string `json:"verification_uri" example:"https://ostrakon.example.com/#/device"`
	VerificationURIComplete string `json:"verification_uri_complete" example:"https://ostrakon.example.com/#/device?code=WDJB-MJHT"`
	ExpiresIn               int64  `json:"expires_in" example:"600"`
	Interval                int64  `json:"interval" example:"5"`
}

// DeviceTokenRequest is the body of the CLI poll.
type DeviceTokenRequest struct {
	DeviceCode string `json:"device_code" example:"mHk3dB0pQ1..."`
}

// DeviceUserCodeRequest is the body of the lookup, approve and deny calls.
type DeviceUserCodeRequest struct {
	UserCode string `json:"user_code" example:"WDJB-MJHT"`
}

// DeviceLookupResponse is what the confirm page shows about a pending request.
type DeviceLookupResponse struct {
	Client    string    `json:"client" example:"ostra CLI"`
	IP        string    `json:"ip" example:"203.0.113.7"`
	UserAgent string    `json:"user_agent" example:"ostra/0.9.0 (linux; amd64)"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	// ViewerIP is the address of the browser asking, to compare with IP.
	ViewerIP string `json:"viewer_ip" example:"203.0.113.7"`
}
