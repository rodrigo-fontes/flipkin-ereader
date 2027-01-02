import hashlib
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from instalar_usb import install_reader


class InstallReaderTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        root = Path(temporary.name)
        self.package = root / "pacote"
        self.package.mkdir()
        self.volume = root / "kindle"
        self.extension = self.volume / "extensions" / "flipkin-reader"
        self.extension.mkdir(parents=True)
        self.installed = self.extension / "leitor"
        self.installed.write_bytes(b"anterior")
        self.installed.chmod(0o711)
        self.position = self.extension / "posicao"
        self.position.write_bytes(b"pagina salva")
        (self.package / "leitor").write_bytes(b"novo executavel")
        (self.package / "leitor.modo").write_text("local\n", encoding="ascii")
        (self.package / "leitor.sha256").write_text(
            hashlib.sha256(b"novo executavel").hexdigest() + "\n", encoding="ascii"
        )

    def test_install_keeps_backup_and_position(self):
        backup = install_reader(self.package, self.volume, accept_local=True)
        self.assertEqual(backup.read_bytes(), b"anterior")
        self.assertEqual(self.installed.read_bytes(), b"novo executavel")
        self.assertEqual(self.installed.stat().st_mode & 0o777, 0o711)
        self.assertEqual(self.position.read_bytes(), b"pagina salva")
        self.assertIsNone(install_reader(self.package, self.volume, accept_local=True))
        self.assertEqual(len(list(self.extension.glob("leitor.backup-*"))), 1)

    def test_local_requires_explicit_acceptance(self):
        with self.assertRaisesRegex(ValueError, "--aceitar-local"):
            install_reader(self.package, self.volume)

    def test_invalid_package_leaves_the_installation_intact(self):
        (self.package / "leitor").write_bytes(b"incorreto")
        with self.assertRaisesRegex(ValueError, "não confere"):
            install_reader(self.package, self.volume, accept_local=True)
        self.assertEqual(self.installed.read_bytes(), b"anterior")
        self.assertFalse(list(self.extension.glob("leitor.backup-*")))

    def test_failed_replacement_can_be_retried(self):
        replace = os.replace

        def fail_installation(source, target):
            if target == self.installed:
                raise OSError("volume indisponível")
            return replace(source, target)

        with patch("instalar_usb.os.replace", side_effect=fail_installation):
            with self.assertRaises(OSError):
                install_reader(self.package, self.volume, accept_local=True)
        self.assertEqual(self.installed.read_bytes(), b"anterior")
        self.assertFalse((self.extension / ".atualizacao-leitor").exists())
        backup = install_reader(self.package, self.volume, accept_local=True)
        self.assertEqual(backup.read_bytes(), b"anterior")
        self.assertEqual(self.installed.read_bytes(), b"novo executavel")


if __name__ == "__main__":
    unittest.main()
