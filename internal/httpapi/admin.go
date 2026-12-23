package httpapi

import (
	"net/http"
	"strings"

	"oak-webadmin/internal/meta"
	"oak-webadmin/internal/service"
	"oak-webadmin/internal/validation"
)

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	users, err := control.Store.ListUsers(r.Context())
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	var request struct {
		Username string   `json:"username"`
		Password string   `json:"password"`
		IsAdmin  bool     `json:"is_admin"`
		Groups   []string `json:"groups"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Username = strings.TrimSpace(request.Username)
	if !validation.Username(request.Username, false) {
		writeError(w, http.StatusBadRequest, "用户名需为 3-32 位小写字母、数字或下划线，以小写字母开头，且不能使用保留名")
		return
	}
	if request.Password != "" && !validation.Password(request.Password, request.Username) {
		writeError(w, http.StatusBadRequest, "管理密码需为 8-128 个字符，且不能包含用户名")
		return
	}
	if request.Groups == nil {
		request.Groups = []string{}
	}
	temporary, err := control.CreateUser(r.Context(), request.Username, request.Password, request.IsAdmin, request.Groups)
	if err != nil {
		serviceError(w, err)
		return
	}
	user, _ := control.Store.User(r.Context(), request.Username)
	writeJSON(w, http.StatusCreated, map[string]any{"user": user, "temporary_password": temporary})
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	var request struct {
		IsAdmin  *bool     `json:"is_admin"`
		Disabled *bool     `json:"disabled"`
		Groups   *[]string `json:"groups"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.IsAdmin == nil && request.Disabled == nil && request.Groups == nil {
		writeError(w, http.StatusBadRequest, "没有需要修改的字段")
		return
	}
	if err := control.UpdateUser(r.Context(), r.PathValue("username"), request.IsAdmin, request.Disabled, request.Groups); err != nil {
		serviceError(w, err)
		return
	}
	user, err := control.Store.User(r.Context(), r.PathValue("username"))
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request, actor meta.User, control *service.Control) {
	username := r.PathValue("username")
	if username == actor.Username {
		writeError(w, http.StatusConflict, "不能删除当前登录的管理员账号")
		return
	}
	if err := control.DeleteUser(r.Context(), username); err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) resetUserPassword(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	var request struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	username := r.PathValue("username")
	if request.Password != "" && !validation.Password(request.Password, username) {
		writeError(w, http.StatusBadRequest, "管理密码需为 8-128 个字符，且不能包含用户名")
		return
	}
	temporary, err := control.ResetManagementPassword(r.Context(), username, request.Password)
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"temporary_password": temporary})
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	groups, err := control.Store.ListGroups(r.Context())
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	var request struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	if !validation.Group(request.Name) {
		writeError(w, http.StatusBadRequest, "用户组名需为 2-48 位，以字母开头，可包含字母、数字、空格、点、横线和下划线")
		return
	}
	if err := control.CreateGroup(r.Context(), request.Name); err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"name": request.Name, "members": []string{}})
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	if err := control.DeleteGroup(r.Context(), r.PathValue("name")); err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) listDatabases(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	databases, err := control.Store.ListDatabases(r.Context())
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"databases": databases, "latest_schema_version": 1})
}

func (s *Server) createDatabase(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	var request struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	if !validation.Database(request.Name) {
		writeError(w, http.StatusBadRequest, "数据库名需为 1-63 位小写字母、数字或下划线，以小写字母开头，且不能是系统库名")
		return
	}
	if err := control.CreateDatabase(r.Context(), request.Name); err != nil {
		serviceError(w, err)
		return
	}
	database, _ := control.Store.Database(r.Context(), request.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"database": database})
}

func (s *Server) migrateDatabase(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	version, err := control.MigrateDatabase(r.Context(), r.PathValue("name"))
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"schema_version": version})
}

func (s *Server) syncAccess(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	if err := control.SyncAccess(r.Context()); err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) getGrants(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	grants, err := control.Store.Grants(r.Context(), r.PathValue("name"))
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, grants)
}

func (s *Server) putGrants(w http.ResponseWriter, r *http.Request, _ meta.User, control *service.Control) {
	var grants meta.Grants
	if !decodeJSON(w, r, &grants) {
		return
	}
	if grants.Users == nil {
		grants.Users = []string{}
	}
	if grants.Groups == nil {
		grants.Groups = []string{}
	}
	if err := control.SetGrants(r.Context(), r.PathValue("name"), grants); err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, grants)
}
