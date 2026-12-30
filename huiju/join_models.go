package huiju

type SinglePayReq struct {
	UserNo                string `json:"userNo" form:"userNo"`
	TradeMerchantNo       string `json:"tradeMerchantNo" form:"tradeMerchantNo"`
	ProductCode           string `json:"productCode" form:"productCode"`
	RequestTime           string `json:"requestTime" form:"requestTime"`
	MerchantOrderNo       string `json:"merchantOrderNo" form:"merchantOrderNo"`
	ReceiverAccountNoEnc  string `json:"receiverAccountNoEnc" form:"receiverAccountNoEnc"`
	ReceiverNameEnc       string `json:"receiverNameEnc" form:"receiverNameEnc"`
	ReceiverAccountType   string `json:"receiverAccountType" form:"receiverAccountType"`
	ReceiverBankChannelNo string `json:"receiverBankChannelNo" form:"receiverBankChannelNo"`
	PaidAmount            string `json:"paidAmount" form:"paidAmount"`
	Currency              string `json:"currency" form:"currency"`
	IsChecked             string `json:"isChecked" form:"isChecked"`
	PaidDesc              string `json:"paidDesc" form:"paidDesc"`
	PaidUse               string `json:"paidUse" form:"paidUse"`
	CallbackUrl           string `json:"callbackUrl" form:"callbackUrl"`
	FirstProductCode      string `json:"firstProductCode" form:"firstProductCode"`
}

func BuildSinglePayReq(bm BodyMap, merchantNo string) SinglePayReq {
	r := SinglePayReq{}
	if bm.Get("userNo") == "" {
		r.UserNo = merchantNo
	} else {
		r.UserNo = bm.Get("userNo")
	}
	r.TradeMerchantNo = bm.Get("tradeMerchantNo")
	r.ProductCode = bm.Get("productCode")
	r.RequestTime = bm.Get("requestTime")
	r.MerchantOrderNo = bm.Get("merchantOrderNo")
	r.ReceiverAccountNoEnc = bm.Get("receiverAccountNoEnc")
	r.ReceiverNameEnc = bm.Get("receiverNameEnc")
	r.ReceiverAccountType = bm.Get("receiverAccountType")
	r.ReceiverBankChannelNo = bm.Get("receiverBankChannelNo")
	r.PaidAmount = bm.Get("paidAmount")
	r.Currency = bm.Get("currency")
	r.IsChecked = bm.Get("isChecked")
	r.PaidDesc = bm.Get("paidDesc")
	r.PaidUse = bm.Get("paidUse")
	r.CallbackUrl = bm.Get("callbackUrl")
	r.FirstProductCode = bm.Get("firstProductCode")
	return r
}

func (r SinglePayReq) SignString() string {
	s := r.UserNo
	if r.TradeMerchantNo != "" {
		s += r.TradeMerchantNo
	}
	s += r.ProductCode
	s += r.RequestTime
	s += r.MerchantOrderNo
	s += r.ReceiverAccountNoEnc
	s += r.ReceiverNameEnc
	s += r.ReceiverAccountType
	if r.ReceiverBankChannelNo != "" {
		s += r.ReceiverBankChannelNo
	}
	s += r.PaidAmount
	s += r.Currency
	s += r.IsChecked
	s += r.PaidDesc
	s += r.PaidUse
	if r.CallbackUrl != "" {
		s += r.CallbackUrl
	}
	if r.FirstProductCode != "" {
		s += r.FirstProductCode
	}
	return s
}

func (r SinglePayReq) ToBodyMap() BodyMap {
	bm := make(BodyMap)
	bm.Set("userNo", r.UserNo)
	if r.TradeMerchantNo != "" {
		bm.Set("tradeMerchantNo", r.TradeMerchantNo)
	}
	bm.Set("productCode", r.ProductCode)
	bm.Set("requestTime", r.RequestTime)
	bm.Set("merchantOrderNo", r.MerchantOrderNo)
	bm.Set("receiverAccountNoEnc", r.ReceiverAccountNoEnc)
	bm.Set("receiverNameEnc", r.ReceiverNameEnc)
	bm.Set("receiverAccountType", r.ReceiverAccountType)
	if r.ReceiverBankChannelNo != "" {
		bm.Set("receiverBankChannelNo", r.ReceiverBankChannelNo)
	}
	bm.Set("paidAmount", r.PaidAmount)
	bm.Set("currency", r.Currency)
	bm.Set("isChecked", r.IsChecked)
	bm.Set("paidDesc", r.PaidDesc)
	bm.Set("paidUse", r.PaidUse)
	if r.CallbackUrl != "" {
		bm.Set("callbackUrl", r.CallbackUrl)
	}
	if r.FirstProductCode != "" {
		bm.Set("firstProductCode", r.FirstProductCode)
	}
	return bm
}

type SinglePayQueryReq struct {
	UserNo          string
	MerchantOrderNo string
}

func BuildSinglePayQueryReq(bm BodyMap, merchantNo string) SinglePayQueryReq {
	r := SinglePayQueryReq{}
	if bm.Get("userNo") == "" {
		r.UserNo = merchantNo
	} else {
		r.UserNo = bm.Get("userNo")
	}
	r.MerchantOrderNo = bm.Get("merchantOrderNo")
	return r
}

func (r SinglePayQueryReq) SignString() string {
	return r.UserNo + r.MerchantOrderNo
}

func (r SinglePayQueryReq) ToBodyMap() BodyMap {
	bm := make(BodyMap)
	bm.Set("userNo", r.UserNo)
	bm.Set("merchantOrderNo", r.MerchantOrderNo)
	return bm
}
