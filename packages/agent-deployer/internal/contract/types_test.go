package contract

import (
	"encoding/json"
	"reflect"
	"testing"
)

const supportRh = `"revision":"7","package":{"reference":"support-rh","digest":"sha256:aa"},"auth":{"mode":"static"},
	"llm":{"provider":"anthropic","models":["claude-sonnet-4-0"]}`

func TestTheImageAndTheEntryOfARequestAreIgnoredWhateverTheyHold(t *testing.T) {
	var current agentDeployment
	if err := json.Unmarshal([]byte("{"+supportRh+"}"), &current); err != nil {
		t.Fatal(err)
	}
	for _, earlier := range []string{
		`"engine":{"image":"another-image:1"},"entry":{"protocol":"ag-ui","port":8084,"path":"/ag-ui"}`,
		`"engine":{"image":""},"entry":{"protocol":"a2a","port":-1}`,
		`"engine":"produced-agent","entry":{"port":"8084"}`,
	} {
		var request agentDeployment
		if err := json.Unmarshal([]byte("{"+supportRh+","+earlier+"}"), &request); err != nil {
			t.Errorf("%s: %v", earlier, err)
			continue
		}
		if !reflect.DeepEqual(request.toDeployment("support-rh"), current.toDeployment("support-rh")) {
			t.Errorf("%s changes the deployment: %+v", earlier, request)
		}
	}
}
