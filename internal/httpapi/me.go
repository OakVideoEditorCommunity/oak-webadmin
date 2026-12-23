package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"oak-webadmin/internal/meta"
	"oak-webadmin/internal/service"
	"oak-webadmin/internal/validation"
)

func (s *Server) myDatabases(w http.ResponseWriter, r *http.Request, user meta.User, control *service.Control) {
	databases, err := control.Store.AccessibleDatabases(r.Context(), user.Username, user.IsAdmin)
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"databases": databases})
}

func (s *Server) myDatabaseCredentials(w http.ResponseWriter, r *http.Request, user meta.User, control *service.Control) {
	password, err := control.DatabaseCredentials(r.Context(), user.Username)
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"username": user.Username, "password": password})
}

func (s *Server) regenerateDatabaseCredentials(w http.ResponseWriter, r *http.Request, user meta.User, control *service.Control) {
	password, err := control.RegenerateDatabasePassword(r.Context(), user.Username)
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"username": user.Username, "password": password})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, user meta.User, control *service.Control) {
	var request struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if !validation.Password(request.NewPassword, user.Username) {
		writeError(w, http.StatusBadRequest, "新密码需为 8-128 个字符，且不能包含用户名")
		return
	}
	if err := control.ChangeManagementPassword(r.Context(), user.Username, request.OldPassword, request.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Database string `json:"database"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Username = strings.TrimSpace(request.Username)
	headerUsername, _ := s.requireHeaderConnectionUser(r)
	if headerUsername != "" {
		if request.Username != "" && request.Username != headerUsername {
			writeError(w, http.StatusForbidden, "请求用户与受信代理身份不一致")
			return
		}
		request.Username = headerUsername
	}
	if request.Username == "" || (request.Password == "" && headerUsername == "") {
		writeError(w, http.StatusBadRequest, "缺少 username 或 password")
		return
	}
	control, _, ok := s.Control()
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "控制面尚未初始化")
		return
	}
	key := remoteAddress(r) + "|" + request.Username
	s.connectLimit.Lock()
	allowed := s.connectLimit.allow(key)
	s.connectLimit.Unlock()
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "尝试次数过多，请稍后再试")
		return
	}
	var user meta.User
	var err error
	if headerUsername != "" {
		_, cfg, _ := s.Control()
		user, _, err = s.externalUser(r, headerUsername, cfg.HeaderAutoProvision)
	} else {
		user, err = control.Store.User(r.Context(), request.Username)
		if err == nil && !control.Store.VerifyUserPassword(r.Context(), request.Username, request.Password) {
			err = meta.ErrNotFound
		}
	}
	if err != nil {
		if errors.Is(err, errExternalDisabled) {
			writeError(w, http.StatusForbidden, err.Error())
			return
		}
		s.connectLimit.Lock()
		s.connectLimit.hit(key)
		s.connectLimit.Unlock()
		writeError(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if user.Disabled {
		writeError(w, http.StatusForbidden, "账号已被禁用")
		return
	}
	connections, err := control.Connections(r.Context(), user, strings.TrimSpace(request.Database))
	if err != nil {
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"databases": connections})
}
