package api

const (
	FDFEBase    = "https://android.clients.google.com/fdfe"
	DetailsURL  = FDFEBase + "/details"
	PurchaseURL = FDFEBase + "/purchase"
	DeliveryURL = FDFEBase + "/delivery"
	SearchURL   = FDFEBase + "/search"

	DefaultDispenserURL = "https://auroraoss.com/api/auth"

	DispenserUserAgent = "com.aurora.store-4.6.1-70"

	ContentTypeProtobuf = "application/x-protobuf"
	ContentTypeForm     = "application/x-www-form-urlencoded"

	HeaderAuthorization = "Authorization"
	HeaderUserAgent     = "User-Agent"
	HeaderDFEDeviceID   = "X-DFE-Device-Id"
	HeaderDFEClientID   = "X-DFE-Client-Id"
	HeaderDFECookie     = "X-DFE-Cookie"
	HeaderDFETargets    = "X-DFE-Encoded-Targets"
	HeaderDFENetType    = "X-DFE-Network-Type"
	HeaderDFEFilters    = "X-DFE-Content-Filters"
	HeaderDFELang       = "X-DFE-UserLanguages"
	HeaderDFEParams     = "X-DFE-Request-Params"
	HeaderDFECheckin    = "X-DFE-Device-Checkin-Consistency-Token"
	HeaderDFEConfig     = "X-DFE-Device-Config-Token"
	HeaderDFEMCCMNC     = "X-DFE-MCCMNC"
	HeaderDFENoPrefetch = "X-DFE-No-Prefetch"
	HeaderLimitAdTrack  = "X-Limit-Ad-Tracking-Enabled"
	HeaderAdID          = "X-Ad-Id"
	HeaderAcceptLang    = "Accept-Language"

	DFEClientID      = "am-android-google"
	DFEEncodedTarget = "CAESN/qigQYC2AMBFfUbyA7SM5Ij/CvfBoIDgxXrBPsDlQUdMfOLAfoFrwEHgAcBrQYhoA0cGt4MKK0Y2gI"

	DefaultUserAgent = "Android-Finsky/41.2.29-23 [0] [PR] 639844241 " +
		"(api=3,versionCode=84122900,sdk=34,device=lynx," +
		"hardware=lynx,product=lynx,platformVersionRelease=14," +
		"model=Pixel%207a,buildId=UQ1A.231205.015," +
		"isWideScreen=0,supportedAbis=arm64-v8a;armeabi-v7a;armeabi)"
)
