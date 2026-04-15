package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/pkg/errors"
)

// Mission property system (PSA) group name — appears in REST paths as
// /api/v4/properties/groups/<name>/...
const missionPropertyGroupName = "channel_mission_demo"

const missionWebSocketEvent = "mission_state_updated"

const missionPropertyTargetTypeChannel = "channel"

// Logical API / JSON keys for mission fields (each maps to its own PSA PropertyField).
const (
	missionKeyState         = "state"
	missionKeyMissionNumber = "mission_number"
	missionKeyOperationName = "operation_name"
	missionKeyOpChannelID   = "op_channel_id"
	missionKeyOpChannelSlug = "op_channel_slug"
)

// missionFieldDef ties API keys to stable PSA field names and field types.
type missionFieldDef struct {
	Key     string
	PSAName string
	Type    model.PropertyFieldType
	// Attrs is set on create for select fields; nil for text.
	Attrs model.StringInterface
}

// MissionStateOptionNames are the human-readable select labels (and API values for "state").
func MissionStateOptionNames() []string {
	return []string{"Planning", "In Progress", "Complete", "Aborted"}
}

func missionStateSelectOptions() model.PropertyOptions[*model.PluginPropertyOption] {
	names := MissionStateOptionNames()
	out := make(model.PropertyOptions[*model.PluginPropertyOption], len(names))
	for i, name := range names {
		out[i] = model.NewPluginPropertyOption(model.NewId(), name)
	}
	return out
}

func stateSelectAttrs() model.StringInterface {
	a := model.StringInterface{}
	a[model.PropertyFieldAttributeOptions] = missionStateSelectOptions()
	return a
}

const numMissionFields = 5

func missionFieldDefs() []missionFieldDef {
	return []missionFieldDef{
		{missionKeyState, "mission_demo_state", model.PropertyFieldTypeSelect, stateSelectAttrs()},
		{missionKeyMissionNumber, "mission_demo_mission_number", model.PropertyFieldTypeText, nil},
		{missionKeyOperationName, "mission_demo_operation_name", model.PropertyFieldTypeText, nil},
		{missionKeyOpChannelID, "mission_demo_op_channel_id", model.PropertyFieldTypeText, nil},
		{missionKeyOpChannelSlug, "mission_demo_op_channel_slug", model.PropertyFieldTypeText, nil},
	}
}

// MissionStateInfo is assembled from PSA property values on the channel.
type MissionStateInfo struct {
	State         string `json:"state"`
	MissionNumber string `json:"mission_number"`
	OperationName string `json:"operation_name"`
	OpChannelID   string `json:"op_channel_id"`
	OpChannelSlug string `json:"op_channel_slug"`
}

// MissionChannelPayload is returned by GET /mission-state/{channel_id}.
type MissionChannelPayload struct {
	Editable bool `json:"editable"`
	// StateOptions lists allowed values for the select "state" field (same order as PSA options).
	StateOptions []string `json:"state_options"`
	MissionStateInfo
}

func encodeTextPropertyValue(s string) json.RawMessage {
	b, err := json.Marshal(s)
	if err != nil {
		return json.RawMessage(`""`)
	}
	return b
}

func decodeTextPropertyValue(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

func parsePluginSelectOptions(field *model.PropertyField) (model.PropertyOptions[*model.PluginPropertyOption], error) {
	if field == nil || field.Attrs == nil {
		return nil, errors.New("missing field attrs")
	}
	raw := field.Attrs[model.PropertyFieldAttributeOptions]
	if raw == nil {
		return nil, errors.New("missing options attr")
	}
	return model.NewPropertyOptionsFromFieldAttrs[*model.PluginPropertyOption](raw)
}

func decodeStatePropertyValue(field *model.PropertyField, raw json.RawMessage) string {
	id := decodeTextPropertyValue(raw)
	if id == "" || field == nil {
		return ""
	}
	opts, err := parsePluginSelectOptions(field)
	if err != nil {
		return id
	}
	for _, o := range opts {
		if o.GetID() == id {
			return o.GetName()
		}
	}
	// Legacy: stored value might have been a free-text label from an older text field.
	if slices.Contains(MissionStateOptionNames(), id) {
		return id
	}
	return ""
}

func encodeStatePropertyValue(field *model.PropertyField, name string) (json.RawMessage, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return encodeTextPropertyValue(""), nil
	}
	if field == nil {
		return nil, errors.New("state field not configured")
	}
	opts, err := parsePluginSelectOptions(field)
	if err != nil {
		return nil, err
	}
	for _, o := range opts {
		if o.GetName() == name {
			return encodeTextPropertyValue(o.GetID()), nil
		}
	}
	return nil, errors.Errorf("invalid state %q", name)
}

func missionStateNameAllowed(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return true
	}
	return slices.Contains(MissionStateOptionNames(), name)
}

func (p *Plugin) ensureMissionPSA() error {
	group, err := p.API.RegisterPropertyGroup(missionPropertyGroupName)
	if err != nil {
		return errors.Wrap(err, "register mission property group")
	}
	p.missionGroupID = group.ID

	p.missionFieldIDs = make(map[string]string)
	p.missionFieldIDToKey = make(map[string]string)

	for _, def := range missionFieldDefs() {
		field, err := p.API.GetPropertyFieldByName(group.ID, "", def.PSAName)
		if field != nil && field.Type != def.Type {
			if delErr := p.API.DeletePropertyField(group.ID, field.ID); delErr != nil {
				p.API.LogWarn("could not delete mission field to change type", "field", def.PSAName, "error", delErr)
			}
			field = nil
		}
		if err != nil || field == nil {
			newField := &model.PropertyField{
				GroupID:    group.ID,
				Name:       def.PSAName,
				Type:       def.Type,
				Attrs:      def.Attrs,
				TargetType: missionPropertyTargetTypeChannel,
				TargetID:   "",
			}
			created, cerr := p.API.CreatePropertyField(newField)
			if cerr != nil {
				field2, err2 := p.API.GetPropertyFieldByName(group.ID, "", def.PSAName)
				if err2 != nil || field2 == nil {
					return errors.Wrapf(cerr, "create property field %s", def.PSAName)
				}
				field = field2
			} else {
				field = created
			}
		}
		p.missionFieldIDs[def.Key] = field.ID
		p.missionFieldIDToKey[field.ID] = def.Key
	}

	if fid := p.missionFieldIDs[missionKeyState]; fid != "" {
		sf, gerr := p.API.GetPropertyField(p.missionGroupID, fid)
		if gerr != nil {
			p.API.LogWarn("could not load mission state field", "error", gerr)
			p.missionStateField = nil
		} else {
			p.missionStateField = sf
		}
	} else {
		p.missionStateField = nil
	}

	return nil
}

func (p *Plugin) searchMissionValuesForChannels(channelIDs []string) ([]*model.PropertyValue, error) {
	if len(channelIDs) == 0 {
		return nil, nil
	}
	perPage := max(50, len(channelIDs)*numMissionFields+20)
	return p.API.SearchPropertyValues(p.missionGroupID, model.PropertyValueSearchOpts{
		TargetType: missionPropertyTargetTypeChannel,
		TargetIDs:  channelIDs,
		PerPage:    perPage,
	})
}

func (p *Plugin) missionInfoFromValuesForChannel(channelID string, values []*model.PropertyValue) MissionStateInfo {
	info := MissionStateInfo{}
	for _, v := range values {
		if v.TargetID != channelID {
			continue
		}
		key, ok := p.missionFieldIDToKey[v.FieldID]
		if !ok {
			continue
		}
		switch key {
		case missionKeyState:
			info.State = decodeStatePropertyValue(p.missionStateField, v.Value)
		case missionKeyMissionNumber:
			info.MissionNumber = decodeTextPropertyValue(v.Value)
		case missionKeyOperationName:
			info.OperationName = decodeTextPropertyValue(v.Value)
		case missionKeyOpChannelID:
			info.OpChannelID = decodeTextPropertyValue(v.Value)
		case missionKeyOpChannelSlug:
			info.OpChannelSlug = decodeTextPropertyValue(v.Value)
		}
	}
	return info
}

func (p *Plugin) getMissionStateForChannel(userID, channelID string) (*MissionChannelPayload, int, error) {
	if !p.API.HasPermissionToChannel(userID, channelID, model.PermissionReadChannel) {
		return nil, http.StatusForbidden, nil
	}
	values, err := p.searchMissionValuesForChannels([]string{channelID})
	if err != nil {
		return nil, http.StatusInternalServerError, errors.Wrap(err, "search property values")
	}
	info := p.missionInfoFromValuesForChannel(channelID, values)
	payload := &MissionChannelPayload{
		Editable:         p.canEditMissionChannel(userID, channelID),
		StateOptions:     MissionStateOptionNames(),
		MissionStateInfo: info,
	}
	return payload, http.StatusOK, nil
}

func (p *Plugin) getMissionStatesBulk(userID string, channelIDs []string) (map[string]*MissionStateInfo, int, error) {
	allowed := make([]string, 0, len(channelIDs))
	for _, cid := range channelIDs {
		if cid == "" || !model.IsValidId(cid) {
			continue
		}
		if p.API.HasPermissionToChannel(userID, cid, model.PermissionReadChannel) {
			allowed = append(allowed, cid)
		}
	}
	out := make(map[string]*MissionStateInfo, len(allowed))
	for _, cid := range allowed {
		out[cid] = &MissionStateInfo{}
	}
	if len(allowed) == 0 {
		return out, http.StatusOK, nil
	}
	values, err := p.searchMissionValuesForChannels(allowed)
	if err != nil {
		return nil, http.StatusInternalServerError, errors.Wrap(err, "search property values")
	}
	for _, cid := range allowed {
		info := p.missionInfoFromValuesForChannel(cid, values)
		out[cid] = &info
	}
	return out, http.StatusOK, nil
}

func (p *Plugin) canEditMissionChannel(userID, channelID string) bool {
	pub := p.API.HasPermissionToChannel(userID, channelID, model.PermissionManagePublicChannelProperties)
	priv := p.API.HasPermissionToChannel(userID, channelID, model.PermissionManagePrivateChannelProperties)
	return pub || priv
}

func (p *Plugin) upsertMissionStatePatch(actorUserID, channelID string, patch map[string]string) (int, error) {
	if !p.canEditMissionChannel(actorUserID, channelID) {
		return http.StatusForbidden, nil
	}
	if len(patch) == 0 {
		return http.StatusBadRequest, errors.New("empty patch")
	}
	for k := range patch {
		if _, ok := p.missionFieldIDs[k]; !ok {
			return http.StatusBadRequest, errors.Errorf("unknown field %q", k)
		}
	}
	for k, v := range patch {
		if k == missionKeyState && v != "" && !missionStateNameAllowed(v) {
			return http.StatusBadRequest, errors.Errorf("invalid state value %q", v)
		}
		fieldID := p.missionFieldIDs[k]
		var raw json.RawMessage
		var encErr error
		if k == missionKeyState {
			raw, encErr = encodeStatePropertyValue(p.missionStateField, v)
		} else {
			raw = encodeTextPropertyValue(v)
		}
		if encErr != nil {
			return http.StatusBadRequest, encErr
		}
		pv := &model.PropertyValue{
			GroupID:    p.missionGroupID,
			FieldID:    fieldID,
			TargetID:   channelID,
			TargetType: missionPropertyTargetTypeChannel,
			Value:      raw,
		}
		if _, err := p.API.UpsertPropertyValue(pv); err != nil {
			return http.StatusInternalServerError, errors.Wrapf(err, "upsert property value for %s", k)
		}
	}

	ch, appErr := p.API.GetChannel(channelID)
	if appErr != nil {
		p.API.LogDebug("Could not load channel for websocket broadcast", "channel_id", channelID, "app_err", appErr.Error())
	}
	broadcast := &model.WebsocketBroadcast{ChannelId: channelID}
	if ch != nil {
		broadcast.TeamId = ch.TeamId
	}
	vals, err := p.searchMissionValuesForChannels([]string{channelID})
	if err != nil {
		return http.StatusOK, nil
	}
	info := p.missionInfoFromValuesForChannel(channelID, vals)
	payload := map[string]any{
		"channel_id":            channelID,
		"editable":              p.canEditMissionChannel(actorUserID, channelID),
		"state_options":         MissionStateOptionNames(),
		missionKeyState:         info.State,
		missionKeyMissionNumber: info.MissionNumber,
		missionKeyOperationName: info.OperationName,
		missionKeyOpChannelID:   info.OpChannelID,
		missionKeyOpChannelSlug: info.OpChannelSlug,
	}
	p.API.PublishWebSocketEvent(missionWebSocketEvent, payload, broadcast)
	return http.StatusOK, nil
}
