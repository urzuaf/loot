package meta

const (
	// AppName is the CLI and application identifier.
	AppName = "hpa"

	// AppVersion is the current release version of hpa.
	AppVersion = "0.1.0-dev"

	// EngineVersion identifies the color pipeline math version.
	// Bump this whenever color adjustments change so cached LUTs are regenerated.
	EngineVersion = "0.17.0"

	// DefaultLUTSize is the default 3D LUT cube resolution (33x33x33).
	DefaultLUTSize = 33

	// Default directory and file names under the user's home directory.
	HomeDirName        = "." + AppName
	PresetsDirName     = "presets"
	CacheDirName       = "cache"
	CacheIndexFilename = "index.json"

	// DefaultUIAddr is the default local address for the preview web server.
	DefaultUIAddr = "127.0.0.1:8080"
)
