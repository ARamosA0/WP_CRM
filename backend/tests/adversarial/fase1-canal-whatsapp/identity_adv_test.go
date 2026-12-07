package adversarial_test

import (
	"slices"
	"testing"
)

// A sender id longer than the 256 bytes the event bus allows as partition
// key (absurd, but Meta-signed) must not make the other messages of the
// same notification die with it.
func TestAdvPipeline_UnIdDeRemitenteEnormeNoTumbaLaNotificacion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "pn-x")
	huge := "PE." + randomText(300)
	e.deliver(hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}, {bsuid: huge, name: "X"}},
		textMsg("wamid.bueno", "", "PE.1", "mensaje bueno", 1765112400),
		textMsg("wamid.enorme", "", huge, "hola", 1765112401)))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	if got := e.texts(org); !slices.Contains(got, "mensaje bueno") {
		t.Errorf("el mensaje bueno se perdió: mensajes = %q; entregas: %q", got, e.notDone())
	}
}

// The same person first writes without BSUID (only the phone) and later
// with BSUID and the same phone: it is one person, so one client and one
// conversation.
func TestAdvPipeline_LaMismaPersonaConYSinBSUIDEsUnSoloCliente(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.business("Lupita", "pn-x")
	e.deliver(hook(t, "pn-x", []contact{{waID: "51911222333", name: "Rosa"}},
		textMsg("wamid.1", "51911222333", "", "sin bsuid", 1765112400)))
	e.deliver(hook(t, "pn-x", []contact{{waID: "51911222333", bsuid: "PE.1349", name: "Rosa"}},
		textMsg("wamid.2", "51911222333", "PE.1349", "con bsuid", 1765112460)))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM leads_clients`); n != 1 {
		t.Errorf("clientes = %d, se esperaba 1 (la misma persona)", n)
	}
	if n := e.count(`SELECT count(*) FROM conversations`); n != 1 {
		t.Errorf("conversaciones = %d, se esperaba 1", n)
	}
}
