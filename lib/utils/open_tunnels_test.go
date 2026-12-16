package utils

import (
	"KawaiiSSH/lib/models"
	"testing"
)

func TestParseOpenTunnel(t *testing.T) {
	line := "jane 4242 0.0 0.1 1 2 ?? S 10:00 0:00.01 ssh -L 44300:alb.internal:443 -i /Users/jane/.ssh/my key -v " +
		"-o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new -o BatchMode=yes -- jane.doe@10.0.0.5 echo kawaiissh-ready-1; sleep 1800"
	want := models.OpenTunnel{PID: "4242", Username: "jane.doe", Host: "10.0.0.5", LocalPort: "44300", RemoteDestination: "alb.internal", RemotePort: "443"}
	if got, ok := ParseOpenTunnel(line); !ok || got != want {
		t.Errorf("ParseOpenTunnel() = %+v, %v; want %+v", got, ok, want)
	}
	if _, ok := ParseOpenTunnel("jane 1 0.0 0.0 1 2 ?? S 10:00 0:00 grep ssh"); ok {
		t.Error("an unrelated process was parsed as a tunnel")
	}
}
