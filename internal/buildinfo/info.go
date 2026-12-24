// Package buildinfo contains public build metadata injected by the packager.
package buildinfo

// RepositoryURL is the project page the application links to.
const RepositoryURL = "https://github.com/ppggff/xggit"

var (
	// FixedStateDirectory pins the regular QA bundle to its own workspace,
	// including when it inherits a state directory from its launcher.
	FixedStateDirectory = ""
	// Optional build-scoped default for isolated acceptance bundles. An explicit
	// runtime directory still wins; released builds leave this empty.
	StateDirectory = ""
	Version        = "0.1.0"
	Build          = "development"
	Channel        = "development"
	Identifier     = "dev.xggit.desktop"
	Feed           = ""
	PublicKey      = ""
)
