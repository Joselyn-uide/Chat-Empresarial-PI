package gui

import "testing"

// Probamos que cada formato del servidor (internal/chat) se entienda bien.
func TestInterpretarLineasDelServidor(t *testing.T) {
	casos := []struct {
		linea, tipo, autor, sede, canal, texto string
	}{
		{"AUTH_OK: ¡Conectado exitosamente al Servidor de Chat Empresarial!", TipoConectado, "", "", "", "¡Conectado exitosamente al Servidor de Chat Empresarial!"},
		{"INFO: te conectaste desde Sede A - Usuarios y estás en #general. Escribe /ayuda para ver los comandos.", TipoInfo, "", "Sede A - Usuarios", "general", ""},
		{"[Ashley · Sede A - Usuarios] Hola desde la VLAN 10", TipoMensaje, "Ashley", "Sede A - Usuarios", "general", "Hola desde la VLAN 10"},
		{"[#sede-a] [Ashley · Sede A - Usuarios] Reunión a las 5", TipoMensaje, "Ashley", "Sede A - Usuarios", "sede-a", "Reunión a las 5"},
		{"[privado de Ivan · Sede A - Servidores] ¿Me pasas el informe?", TipoPrivado, "Ivan", "Sede A - Servidores", "", "¿Me pasas el informe?"},
		{"*** Darwin · Sede B - Usuarios se unió al chat ***", TipoEntra, "Darwin", "Sede B - Usuarios", "", ""},
		{"*** Darwin · Sede B - Usuarios salió del chat ***", TipoSale, "Darwin", "Sede B - Usuarios", "", ""},
		{"*** Darwin fue expulsado por un administrador ***", TipoExpulsion, "Darwin", "", "", ""},
		{"*** ANUNCIO de Ivan: Mañana se reinicia el servidor: guarden todo ***", TipoAnuncio, "Ivan", "", "", "Mañana se reinicia el servidor: guarden todo"},
		{"ALERTA_SEGURIDAD: 3 conexiones rechazadas desde 10.10.30.100 (Sede A - Invitados) en menos de 2m0s", TipoAlerta, "", "", "", "3 conexiones rechazadas desde 10.10.30.100 (Sede A - Invitados) en menos de 2m0s"},
		{"ACCESO_DENEGADO: el comando /seguridad es exclusivo del rol Administrador", TipoDenegado, "", "", "", "el comando /seguridad es exclusivo del rol Administrador"},
		{"ERROR: no tienes permiso para entrar a ese canal", TipoError, "", "", "", "no tienes permiso para entrar a ese canal"},
		{"CANAL: ahora estás en #sede-a (Solo personal de la Sede A)", TipoCanal, "", "", "sede-a", "Solo personal de la Sede A"},
		{"Servidor recibido -> Hola (con paréntesis) (#general)", TipoRecibido, "", "", "", "Hola (con paréntesis)"},
		{"EXPULSADO: el administrador Ivan te sacó del chat", TipoExpulsadoYo, "", "", "", "el administrador Ivan te sacó del chat"},
		{"Comandos: /canales  /canal <nombre>", TipoSistema, "", "", "", "Comandos: /canales  /canal <nombre>"},
	}
	for _, c := range casos {
		ev, listo := NewInterprete().Procesar(c.linea)
		if !listo || ev.Tipo != c.tipo || ev.Autor != c.autor || ev.Sede != c.sede || ev.Canal != c.canal || (c.texto != "" && ev.Texto != c.texto) {
			t.Errorf("%q => %+v", c.linea, ev)
		}
	}
}

func TestInterpretarCanalesYConectados(t *testing.T) {
	in := NewInterprete()
	ev, _ := in.Procesar("#admin - Solo administradores (1 conectados) (sin acceso)")
	if ev.Tipo != TipoCanalInfo || ev.Canal != "admin" || ev.Acceso || ev.Conectados != 1 {
		t.Errorf("canal sin acceso mal leído: %+v", ev)
	}
	ev, _ = in.Procesar("#general - Toda la empresa (2 conectados) <- estás aquí")
	if !ev.Actual || !ev.Acceso {
		t.Errorf("canal actual mal leído: %+v", ev)
	}
	ev, _ = in.Procesar("Usuarios conectados: Ashley · Sede A - Usuarios, Ivan · Sede A - Servidores")
	if ev.Tipo != TipoConectados || len(ev.Lista) != 2 || ev.Lista[1].Usuario != "Ivan" || ev.Lista[1].Sede != "Sede A - Servidores" {
		t.Errorf("conectados mal leídos: %+v", ev)
	}
}

// El panel llega en varias líneas y debe salir como un solo evento.
func TestPanelDeSeguridadEnUnSoloEvento(t *testing.T) {
	in := NewInterprete()
	lineas := []string{
		"=========== PANEL DE SEGURIDAD ===========",
		"Conectados (1/3):",
		"  - Ivan · Local - Este equipo | Administrador | #general | desde 17:40 | 127.0.0.1:5000",
		"==========================================",
	}
	var ultimo Evento
	listos := 0
	for _, l := range lineas {
		if ev, ok := in.Procesar(l); ok {
			listos++
			ultimo = ev
		}
	}
	if listos != 1 || ultimo.Tipo != TipoPanel || len(ultimo.Lineas) != 2 {
		t.Fatalf("panel mal armado: %d eventos, %+v", listos, ultimo)
	}
}

func TestDifusorGuardaYReparte(t *testing.T) {
	d := NewDifusor()
	d.Publicar(Evento{Tipo: TipoSistema, Texto: "antes"})
	ch, anteriores := d.Suscribir()
	if len(anteriores) != 1 {
		t.Fatalf("esperábamos 1 evento guardado, hubo %d", len(anteriores))
	}
	d.Publicar(Evento{Tipo: TipoSistema, Texto: "después"})
	if ev := <-ch; ev.Texto != "después" {
		t.Errorf("llegó %q", ev.Texto)
	}
	d.Cancelar(ch)
}
