package shouxinyi

type ResponseBack struct {
	Data string `json:"data"`
}

type CommonReq struct {
	Hmac      string `json:"hmac"`
	RequestId string `json:"requestId"`
}

func (r *CommonReq) ReqID() string {
	return r.RequestId
}

func (r *CommonReq) SetHmac(hmac string) {
	r.Hmac = hmac
}
