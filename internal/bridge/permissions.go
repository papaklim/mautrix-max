package bridge

import (
	"strings"

	"maunium.net/go/mautrix/id"
)

type PermissionLevel int

const (
	PermissionDeny PermissionLevel = iota
	PermissionRelay
	PermissionUser
	PermissionAdmin
)

func ParsePermissionLevel(level string) PermissionLevel {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "admin":
		return PermissionAdmin
	case "user":
		return PermissionUser
	case "relay":
		return PermissionRelay
	default:
		return PermissionDeny
	}
}

func (p PermissionLevel) String() string {
	switch p {
	case PermissionAdmin:
		return "admin"
	case PermissionUser:
		return "user"
	case PermissionRelay:
		return "relay"
	default:
		return "deny"
	}
}

func GetUserPermission(mxid id.UserID) PermissionLevel {
	if mxid == "" {
		return PermissionDeny
	}

	// Exact UserID match (e.g. @admin:example.com).
	if AppConfig.Bridge.Permissions != nil {
		if permStr, ok := AppConfig.Bridge.Permissions[string(mxid)]; ok {
			return ParsePermissionLevel(permStr)
		}
	}

	if adminMXID := GetAdminMXID(); adminMXID != "" && mxid == id.UserID(adminMXID) {
		return PermissionAdmin
	}

	// Server domain match (e.g. example.com).
	parts := strings.SplitN(string(mxid), ":", 2)
	if len(parts) == 2 {
		serverDomain := parts[1]
		if AppConfig.Bridge.Permissions != nil {
			if permStr, ok := AppConfig.Bridge.Permissions[serverDomain]; ok {
				return ParsePermissionLevel(permStr)
			}
		}
		// Default to user permission for accounts on the bridge's own homeserver domain.
		if serverDomain == AppConfig.Homeserver.Domain || (as != nil && serverDomain == as.HomeserverDomain) {
			if AppConfig.Bridge.Permissions == nil || AppConfig.Bridge.Permissions["*"] != "deny" {
				return PermissionUser
			}
		}
	}

	// Wildcard "*" fallback.
	if AppConfig.Bridge.Permissions != nil {
		if permStr, ok := AppConfig.Bridge.Permissions["*"]; ok {
			return ParsePermissionLevel(permStr)
		}
	}

	return PermissionDeny
}

func HasPermission(mxid id.UserID, minLevel PermissionLevel) bool {
	return GetUserPermission(mxid) >= minLevel
}
