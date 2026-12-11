package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/RZhurakovskiy/agent/server/models"
	"github.com/RZhurakovskiy/agent/server/services"
)

/* GET /api/launch-profiles: список доступных профилей запуска (id, имя, описание) */
func GetLaunchProfiles(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "Только GET разрешён", http.StatusMethodNotAllowed)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(map[string]any{
		"enabled":  services.LaunchEnabled(),
		"profiles": services.ListLaunchProfiles(),
	})
}

/* POST /api/start-processes: запускает процесс по идентификатору профиля. Сырая команда от клиента не принимается */
func StartProcess(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "Только POST разрешён", http.StatusMethodNotAllowed)
		return
	}

	var req models.StartProcessRequest
	if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
		http.Error(writer, "Неверный JSON. Ожидается: {\"profileId\": \"...\"}", http.StatusBadRequest)
		return
	}

	result, profile, err := services.StartProfile(req.ProfileID)
	if err != nil {
		status := http.StatusBadRequest
		switch {
		case errors.Is(err, services.ErrLaunchDisabled):
			status = http.StatusForbidden
		case errors.Is(err, services.ErrUnknownProfile):
			status = http.StatusNotFound
		}
		writeJSONError(writer, status, err.Error())
		return
	}

	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(models.StartProcessResponse{
		PID:       result.PID,
		ProfileID: profile.ID,
		Name:      profile.Name,
		Msg:       result.Msg,
	})
}

func writeJSONError(writer http.ResponseWriter, status int, message string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	json.NewEncoder(writer).Encode(map[string]any{"message": message})
}
