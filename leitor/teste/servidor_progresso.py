"""Servidor HTTP local para simular o endpoint de lote de progresso."""
import argparse
import json
from http.server import BaseHTTPRequestHandler, HTTPServer


class LotesDeProgresso(BaseHTTPRequestHandler):
    def responder(self, status, dados):
        dados = {**dados, "hora_servidor": "2026-12-12T15:01:00Z"}
        corpo = json.dumps(dados).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(corpo)))
        self.end_headers()
        self.wfile.write(corpo)

    def do_POST(self):
        if self.path != "/functions/v1/aparelho/v1/lote":
            self.responder(404, {"erro": "nao_encontrado", "mensagem": "Caminho inexistente."})
            return
        try:
            tamanho = int(self.headers.get("Content-Length", "0"))
            if not 0 < tamanho <= 256 * 1024:
                self.responder(413, {"erro": "lote_grande_demais", "mensagem": "Lote grande demais."})
                return
            lote = json.loads(self.rfile.read(tamanho))
            registros = lote["registros"]
            ids = [registro["id"] for registro in registros]
            if not self.headers.get("Authorization", "").startswith("Bearer "):
                self.responder(401, {"erro": "token_invalido", "mensagem": "Token ausente."})
                return
            # O aparelho vem do token; o servidor de teste o deduz do prefixo do primeiro id.
            aparelho = ids[0].rsplit("-", 1)[0]
            if not aparelho or not 0 < len(ids) <= 100 or len(set(ids)) != len(ids):
                raise ValueError("lote inválido")
            if not all(id_registro.startswith(aparelho + "-") for id_registro in ids):
                raise ValueError("id de outro aparelho")
        except (ValueError, TypeError, KeyError, AttributeError):
            self.responder(400, {"erro": "requisicao_invalida", "mensagem": "Pedido inválido."})
            return

        resultados = []
        for registro in registros:
            id_registro = registro["id"]
            posicao = registro.get("pos_bp")
            anterior = self.server.aplicados.get(id_registro)
            if (
                registro.get("tipo") != "progresso"
                or not registro.get("chave_livro")
                or type(posicao) is not int
                or not 0 <= posicao <= 10000
                or (anterior is not None and anterior != registro)
            ):
                resultados.append({"id": id_registro, "situacao": "rejeitado", "motivo": "formato_invalido"})
            elif anterior is not None:
                resultados.append({"id": id_registro, "situacao": "ja_aplicado"})
            else:
                self.server.aplicados[id_registro] = registro
                resultados.append({"id": id_registro, "situacao": "aplicado"})
        print(json.dumps(resultados), flush=True)
        if self.server.interromper:
            self.server.interromper = False
            self.close_connection = True
            return
        self.responder(200, {"resultados": resultados})

    def log_message(self, *_):
        pass


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--porta", type=int, default=8765)
    parser.add_argument("--interromper-primeira-resposta", action="store_true")
    args = parser.parse_args()
    with HTTPServer(("127.0.0.1", args.porta), LotesDeProgresso) as servidor:
        servidor.aplicados = {}
        servidor.interromper = args.interromper_primeira_resposta
        print(f"http://127.0.0.1:{servidor.server_port}", flush=True)
        servidor.serve_forever()
