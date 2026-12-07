package bridge

import (
	"context"
	"log"
	"sync"

	maxgo "github.com/papaklim/mautrix-max/pkg/maxgo"
	"maunium.net/go/mautrix/id"
)

type UserManager struct {
	db    *Database
	users map[id.UserID]*User
	mu    sync.RWMutex
}

var globalUserManager *UserManager

func NewUserManager(db *Database) *UserManager {
	um := &UserManager{
		db:    db,
		users: make(map[id.UserID]*User),
	}
	globalUserManager = um
	if db != nil {
		if dbUsers, err := db.GetAllUsers(); err == nil {
			for _, dbu := range dbUsers {
				um.users[dbu.MXID] = NewUser(dbu, db)
			}
			log.Printf("[UserManager] Preloaded %d users from DB into memory", len(dbUsers))
		}
	}
	return um
}

func (um *UserManager) GetUserByMXID(mxid id.UserID, createIfMissing bool) *User {
	if mxid == "" {
		return nil
	}

	um.mu.RLock()
	u, ok := um.users[mxid]
	um.mu.RUnlock()
	if ok {
		return u
	}

	um.mu.Lock()
	defer um.mu.Unlock()

	// Двойная проверка под локом
	if u, ok := um.users[mxid]; ok {
		return u
	}

	// Поиск в базе данных
	if um.db != nil {
		dbUser, err := um.db.GetUser(mxid)
		if err != nil {
			log.Printf("[UserManager] Error loading user %s from DB: %v", mxid, err)
		}
		if dbUser != nil {
			u = NewUser(dbUser, um.db)
			um.users[mxid] = u
			return u
		}
	}

	if !createIfMissing {
		return nil
	}

	// Создаем нового пользователя
	dbUser := &DBUser{
		MXID:     mxid,
		DeviceID: "",
		IsAuthed: false,
	}
	if um.db != nil {
		_ = um.db.SaveUser(dbUser)
	}
	u = NewUser(dbUser, um.db)
	um.users[mxid] = u
	log.Printf("[UserManager] Created new User instance for %s", mxid)
	return u
}

func (um *UserManager) GetUserByViewerID(viewerID int64) *User {
	if viewerID == 0 {
		return nil
	}
	um.mu.RLock()
	defer um.mu.RUnlock()

	for _, u := range um.users {
		if u.MaxViewerID == viewerID {
			return u
		}
	}
	return nil
}

func (um *UserManager) GetUserByControlRoom(roomID id.RoomID) *User {
	if roomID == "" {
		return nil
	}
	um.mu.RLock()
	defer um.mu.RUnlock()

	for _, u := range um.users {
		if u.ControlRoomID == roomID {
			return u
		}
	}
	return nil
}

func (um *UserManager) GetAllUsers() []*User {
	um.mu.RLock()
	defer um.mu.RUnlock()

	res := make([]*User, 0, len(um.users))
	for _, u := range um.users {
		res = append(res, u)
	}
	return res
}

func (um *UserManager) StartAll(ctx context.Context) {
	if um.db == nil {
		return
	}

	dbUsers, err := um.db.GetAllAuthedUsers()
	if err != nil {
		log.Printf("[UserManager StartAll Err] %v", err)
		return
	}

	log.Printf("[UserManager] Starting MAX clients for %d authorized users...", len(dbUsers))
	for _, dbu := range dbUsers {
		u := um.GetUserByMXID(dbu.MXID, true)
		if u != nil && u.IsAuthed && u.Token != "" {
			_ = u.StartClient(ctx)
		}
	}
}

func (um *UserManager) StopAll() {
	um.mu.RLock()
	defer um.mu.RUnlock()

	for _, u := range um.users {
		u.StopClient()
	}
}

func (um *UserManager) GetUserByRoomID(roomID id.RoomID) *User {
	if roomID == "" {
		return nil
	}
	um.mu.RLock()
	for _, u := range um.users {
		u.mu.RLock()
		for _, rid := range u.PortalRooms {
			if rid == roomID {
				u.mu.RUnlock()
				um.mu.RUnlock()
				return u
			}
		}
		u.mu.RUnlock()
	}
	um.mu.RUnlock()

	if um.db != nil {
		if portal, err := um.db.GetPortalByRoomID(roomID); err == nil && portal != nil {
			if portal.ReceiverMXID != "" {
				return um.GetUserByMXID(id.UserID(portal.ReceiverMXID), false)
			}
		}
	}
	return nil
}

func findUserByRoomID(roomID id.RoomID) *User {
	if globalUserManager != nil {
		return globalUserManager.GetUserByRoomID(roomID)
	}
	return nil
}

func GetPrimaryUser() *User {
	if globalUserManager == nil {
		return nil
	}
	adminMXID := GetAdminMXID()
	return globalUserManager.GetUserByMXID(adminMXID, true)
}

func GetPrimaryClient() *maxgo.Client {
	if u := GetPrimaryUser(); u != nil && u.MaxClient != nil {
		return u.MaxClient
	}
	return nil
}

// getAnyOnlineClient возвращает клиент любого авторизованного и подключенного пользователя
func getAnyOnlineClient() *maxgo.Client {
	if globalUserManager != nil {
		for _, u := range globalUserManager.GetAllUsers() {
			if u.MaxClient != nil && u.MaxClient.IsConnected() {
				return u.MaxClient
			}
		}
	}
	if client := GetPrimaryClient(); client != nil && client.IsConnected() {
		return client
	}
	return nil
}
