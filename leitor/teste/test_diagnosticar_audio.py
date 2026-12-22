import os
from pathlib import Path
import shutil
import socket
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "kindle" / "extensions" / "flipkin-reader" / "diagnosticar-audio.sh"
FAKE_MAC = "11_22_33_44_55_66"
FAKE_NAME = "Fone Ficticio de QA"


class AudioDiagnosticTest(unittest.TestCase):
    def collect(self, mode):
        with tempfile.TemporaryDirectory() as scratch:
            directory = Path(scratch)
            shutil.copyfile(SCRIPT, directory / SCRIPT.name)
            binaries = directory / "bin"
            binaries.mkdir()

            def command(name, body):
                executable = binaries / name
                executable.write_text("#!/bin/sh\n" + body)
                executable.chmod(0o755)

            command("timeout", 'shift\nexec "$@"\n')
            command("lipc-probe", """case "$2" in *playermgr) printf 'w str Open\nrc int InPlayback\n';; *) printf 'rw int BTenable\n';; esac\n""")
            command(
                "lipc-get-prop",
                f'case "$2" in BTconnectedDevName) printf "%s\\n" "{FAKE_NAME}";; *) echo 1;; esac\n',
            )
            command(
                "dbus-send",
                f"""case "$*" in
  *NameHasOwner*) if [ "$CASO_BLUEZ" = no-daemon ]; then echo 'boolean false'; else echo 'boolean true'; fi ;;
  *GetManagedObjects*) if [ "$CASO_BLUEZ" != modern ]; then exit 1; fi
    cat <<'DBUS'
object path "/org/bluez/hci0/dev_{FAKE_MAC}"
string "org.bluez.Adapter1"
string "org.bluez.Device1"
string "{FAKE_NAME}"
DBUS
    ;;
  *DefaultAdapter*) [ "$CASO_BLUEZ" = legacy ] ;;
  *) exit 1 ;;
esac
""",
            )
            command("paplay", "exit 0\n")
            command(
                "pactl",
                f"""case "$*" in
  'get-default-sink') exit 1 ;;
  'info') echo 'Default Sink: bluez_sink.{FAKE_MAC}.a2dp_sink' ;;
  'list cards') cat <<'CARDS'
Card #1
    Name: bluez_card.{FAKE_MAC}
    Active Profile: a2dp_sink
Card #2
    Name: bluez_card.33_44_55_66_77_88
    Active Profile: headset_head_unit
Card #3
    Name: alsa_card.internal
    Active Profile: off
CARDS
  ;;
  'list sinks') cat <<'SINKS'
Sink #2
    State: SUSPENDED
    Name: bluez_sink.{FAKE_MAC}.a2dp_sink
    Mute: no
SINKS
  ;;
  'list short sink-inputs') printf '4\\t2\\t%s\\n' '{FAKE_NAME}' ;;
  *) exit 1 ;;
esac
""",
            )
            environment = {
                **os.environ,
                "PATH": f"{binaries}:/usr/bin:/bin",
                "CASO_BLUEZ": mode,
            }
            with socket.socket(socket.AF_UNIX) as pulse:
                address = directory / "fixture-pulse"
                pulse.bind(str(address))
                environment["PULSE_SERVER"] = f"unix:{address}"
                result = subprocess.run(
                    ["/bin/sh", str(directory / SCRIPT.name)],
                    env=environment,
                    capture_output=True,
                    check=True,
                    text=True,
                )
            recorded = (directory / "audio-oasis.log").read_text() + result.stdout + result.stderr
            self.assertNotIn(str(address), recorded)
            self.assertNotIn(FAKE_NAME, recorded)
            self.assertNotIn(FAKE_MAC, recorded)
            return recorded

    def test_modern_bluez_and_pulse_report_only_capabilities(self):
        report = self.collect("modern")
        for key in (
            "bluez-object-manager=sim",
            "bluez-adapter1=1",
            "bluez-device1=1",
            "paplay=disponivel",
            "pulse-env-socket=sim",
            "pactl=bluetooth",
            "cartoes-bt=2",
            "perfis-a2dp=1",
            "perfis-chamada=1",
            "perfis-off=0",
            "com.lab126.playermgr\nw str Open",
            "playermgr-InPlayback=1",
            "saida-bt=2 estado=SUSPENDED",
            "fluxo-na-saida=2",
        ):
            self.assertIn(key, report)

    def test_legacy_and_daemon_absence_are_distinct(self):
        self.assertIn("bluez-legacy-manager=sim", self.collect("legacy"))
        absent = self.collect("no-daemon")
        self.assertIn("bluez=sem-servico", absent)
        self.assertNotIn("bluez-device1", absent)
        self.assertNotIn("bluez-legacy-manager", absent)


if __name__ == "__main__":
    unittest.main()
