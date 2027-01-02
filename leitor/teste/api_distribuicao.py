"""Confere a separação dos pacotes ARMv7 sem fazer chamadas à API."""

import os
from pathlib import Path
import subprocess
import tempfile
import unittest


LEITOR = Path(__file__).resolve().parent.parent
AMBIENTES = ("https://teste.invalid/api/v1", "https://distribuicao.invalid/api/v1")


class ApiDistribuicao(unittest.TestCase):
    def empacotar(self, destino, api):
        return subprocess.run(
            ["sh", "empacotar.sh", str(destino)],
            cwd=LEITOR,
            env={**os.environ, "FLIPKIN_READER_VERSION": "1.2.3456", "FLIPKIN_DEVICE_API": api},
            capture_output=True,
            text=True,
        )

    def test_ambientes_e_leitura_local(self):
        # Reutilizar o destino também detecta configuração herdada do build anterior.
        with tempfile.TemporaryDirectory() as pasta:
            destino = Path(pasta)
            for api in (*AMBIENTES, ""):
                with self.subTest(api=api):
                    resultado = self.empacotar(destino, api)
                    self.assertEqual(resultado.returncode, 0, resultado.stderr)
                    modo_esperado = "integrado" if api else "local"
                    self.assertEqual((destino / "leitor.modo").read_text(encoding="ascii").strip(), modo_esperado)
                    dados = (destino / "leitor").read_bytes()
                    for endereco in AMBIENTES:
                        presente = endereco.encode("ascii") + b"\0" in dados
                        self.assertEqual(presente, endereco == api, endereco)

    def test_recusa_endereco_invalido_antes_de_compilar(self):
        for api in ("http://teste.invalid", "https://", "https://nome@localhost:9443",
                    "https://teste.invalid/?a=1", "https://teste.invalid/#parte"):
            with self.subTest(api=api), tempfile.TemporaryDirectory() as pasta:
                destino = Path(pasta)
                resultado = self.empacotar(destino, api)
                self.assertNotEqual(resultado.returncode, 0)
                self.assertIn("Endereço da API inválido", resultado.stderr)
                self.assertFalse((destino / "leitor").exists())


if __name__ == "__main__":
    unittest.main()
