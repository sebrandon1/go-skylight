package cmd

const (
	// Config file key names
	cfgEmail             = "SKYLIGHT_EMAIL"
	cfgPassword          = "SKYLIGHT_PASSWORD"
	cfgToken             = "SKYLIGHT_TOKEN"
	cfgUserID            = "SKYLIGHT_USER_ID"
	cfgFrameID           = "SKYLIGHT_FRAME_ID"
	cfgRefreshToken      = "SKYLIGHT_REFRESH_TOKEN"
	cfgDeviceFingerprint = "SKYLIGHT_DEVICE_FINGERPRINT"
	cfgOutput            = "SKYLIGHT_OUTPUT"
	cfgQuiet             = "SKYLIGHT_QUIET"

	// Cobra Use strings / flag names shared across commands
	flagRefreshToken = "refresh-token"
	flagEmojiIcon    = "emoji-icon"
	subCreate        = "create"
	subList          = "list"
	subDelete        = "delete"
	subUpdate        = "update"
	subGet           = "get"
	subInfo          = "info"
	subShow          = "show"
	subSet           = "set"
	subConfig        = "config"
	subFrame         = "frame"
	subChore         = "chore"
	subMeal          = "meal"
	subReward        = "reward"
	subLogin         = "login"
	subPoints        = "points"
	subDate          = "date"
	flagProfileID    = "profile-id"
	flagCategoryID   = "category-id"
	subTitle         = "title"
	subType          = "type"
	subDeleteItem    = "delete-item"
	subCategory      = "category"
	subProfile       = "profile"
	subLabel         = "label"

	// Frame update flag names
	flagScreensaverShowWeather = "screensaver-show-weather"
	flagScreensaverShowEvents  = "screensaver-show-events"
	flagHideTabs               = "hide-tabs"
	flagShowTabs               = "show-tabs"
	flagDeviceID               = "device-id"
)
