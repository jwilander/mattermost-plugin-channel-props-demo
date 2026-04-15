package command

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/mattermost/mattermost/server/public/pluginapi"
	"github.com/stretchr/testify/assert"
)

type env struct {
	client *pluginapi.Client
	api    *plugintest.API
}

func setupTest() *env {
	api := &plugintest.API{}
	driver := &plugintest.Driver{}
	client := pluginapi.NewClient(api, driver)

	return &env{
		client: client,
		api:    api,
	}
}

func TestMissionDemoCommand(t *testing.T) {
	assert := assert.New(t)
	env := setupTest()

	env.api.On("RegisterCommand", &model.Command{
		Trigger:          missionDemoCommandTrigger,
		AutoComplete:     true,
		AutoCompleteDesc: "Channel mission PSA demo help",
		AutoCompleteHint: "",
		AutocompleteData: model.NewAutocompleteData("mission-demo", "", "Show how to view mission state"),
	}).Return(nil)
	cmdHandler := NewCommandHandler(env.client)

	args := &model.CommandArgs{
		Command: "/mission-demo",
	}
	response, err := cmdHandler.Handle(args)
	assert.Nil(err)
	assert.Contains(response.Text, "property system")
}
