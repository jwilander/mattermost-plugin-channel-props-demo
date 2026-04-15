package command

import (
	"fmt"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/pluginapi"
)

type Handler struct {
	client *pluginapi.Client
}

type Command interface {
	Handle(args *model.CommandArgs) (*model.CommandResponse, error)
	executeMissionDemoCommand(args *model.CommandArgs) *model.CommandResponse
}

const missionDemoCommandTrigger = "mission-demo"

// Register all your slash commands in the NewCommandHandler function.
func NewCommandHandler(client *pluginapi.Client) Command {
	err := client.SlashCommand.Register(&model.Command{
		Trigger:          missionDemoCommandTrigger,
		AutoComplete:     true,
		AutoCompleteDesc: "Channel mission PSA demo help",
		AutoCompleteHint: "",
		AutocompleteData: model.NewAutocompleteData(missionDemoCommandTrigger, "", "Show how to view mission state"),
	})
	if err != nil {
		client.Log.Error("Failed to register command", "error", err)
	}
	return &Handler{
		client: client,
	}
}

// ExecuteCommand hook calls this method to execute the commands that were registered in the NewCommandHandler function.
func (c *Handler) Handle(args *model.CommandArgs) (*model.CommandResponse, error) {
	fields := strings.Fields(args.Command)
	if len(fields) == 0 {
		return &model.CommandResponse{
			ResponseType: model.CommandResponseTypeEphemeral,
			Text:         "Empty command",
		}, nil
	}
	trigger := strings.TrimPrefix(fields[0], "/")
	switch trigger {
	case missionDemoCommandTrigger:
		return c.executeMissionDemoCommand(args), nil
	default:
		return &model.CommandResponse{
			ResponseType: model.CommandResponseTypeEphemeral,
			Text:         fmt.Sprintf("Unknown command: %s", args.Command),
		}, nil
	}
}

func (c *Handler) executeMissionDemoCommand(_ *model.CommandArgs) *model.CommandResponse {
	return &model.CommandResponse{
		ResponseType: model.CommandResponseTypeEphemeral,
		Text: "Mission fields use the **property system** (PSA): one PSA text field per attribute on this channel. " +
			"Use the **Mission** channel header button to view or edit (if you can manage channel properties). " +
			"Updates use `PUT /plugins/<plugin-id>/api/v1/mission-state/<channel_id>` with a JSON object of string fields.",
	}
}
