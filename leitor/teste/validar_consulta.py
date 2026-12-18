"""Exercita a consulta e o lote de teste pela CLI com EPUBs e posições temporários."""
import argparse
import json
import subprocess
import sys
import tempfile
from pathlib import Path
from zipfile import ZipFile


def gerar_livros(diretorio):
    primeiro = diretorio / "primeiro.epub"
    segundo = diretorio / "segundo.epub"
    gerador = Path(__file__).with_name("gerar_epub.py")
    subprocess.run([sys.executable, gerador, primeiro], check=True)
    with ZipFile(primeiro) as original, ZipFile(segundo, "w") as novo:
        for entrada in original.infolist():
            dados = original.read(entrada)
            if entrada.filename == "livro/pacote.opf":
                dados = dados.replace("O mapa das marés".encode(), "O segundo mapa".encode())
            novo.writestr(entrada, dados)
    return primeiro, segundo


def conferir(condicao, mensagem):
    if not condicao:
        raise AssertionError(mensagem)


def validar_resposta_lote(leitor, diretorio, pedido):
    lote = diretorio / "lote.json"
    resposta = diretorio / "resposta-lote.json"
    primeiro_id = pedido["registros"][0]["id"]
    segundo_id = "K7MQ3TW4XA-000121"
    pedido["registros"].append({**pedido["registros"][0], "id": segundo_id})
    lote.write_text(json.dumps(pedido), encoding="utf-8")
    enviado = lote.read_bytes()

    def conferir_resposta(resultados, acoes, ok=True, erro=None):
        resposta.write_text(json.dumps({"ok": ok, "dados": {"resultados": resultados}}), encoding="utf-8")
        recebida = resposta.read_bytes()
        processo = subprocess.run(
            [leitor, "-conferir-lote", lote, "-resposta-lote", resposta],
            text=True,
            capture_output=True,
            check=erro is None,
        )
        if erro is None:
            previa = json.loads(processo.stdout)
            conferir(previa["lote_id"] == pedido["lote_id"] and previa["resposta_ok"] == ok, str(previa))
            conferir([registro["id"] for registro in previa["registros"]] == [primeiro_id, segundo_id], str(previa))
            conferir([registro["acao_fila"] for registro in previa["registros"]] == acoes, str(previa))
        else:
            conferir(processo.returncode != 0 and not processo.stdout and erro in processo.stderr, processo.stderr)
        reenvio = subprocess.run(
            [leitor, "-conferir-lote", lote, "-resposta-lote", resposta, "-prever-reenvio"],
            text=True,
            capture_output=True,
            check=erro is None,
        )
        if erro is None:
            pendentes = [registro for registro, acao in zip(pedido["registros"], acoes) if acao == "manter_na_fila"]
            esperado = {"registros": pendentes}
            if pendentes:
                aparelho, sequencia = pendentes[0]["id"].split("-", 1)
                esperado["lote_id"] = f"{aparelho}-b-{sequencia}"
            conferir(json.loads(reenvio.stdout) == esperado, f"reenvio inesperado: {reenvio.stdout}")
        else:
            conferir(reenvio.returncode != 0 and not reenvio.stdout and erro in reenvio.stderr, reenvio.stderr)
        conferir(lote.read_bytes() == enviado and resposta.read_bytes() == recebida, "a conferência alterou os JSONs")

    aplicado = {"id": primeiro_id, "situacao": "aplicado"}
    confirmado = {"id": segundo_id, "situacao": "confirmado"}
    repetido = {"id": primeiro_id, "situacao": "ja_aplicado"}
    rejeitado = {"id": segundo_id, "situacao": "rejeitado", "motivo": "formato_invalido"}
    sem_ficha = {"id": segundo_id, "situacao": "retido", "motivo": "livro_sem_ficha"}
    conferir_resposta([confirmado, aplicado], ["confirmar", "confirmar"])
    conferir_resposta([repetido, rejeitado], ["confirmar", "descartar_rejeitado"])
    conferir_resposta([repetido, sem_ficha], ["confirmar", "manter_na_fila"])
    conferir_resposta([repetido, {**sem_ficha, "situacao": "rejeitado"}], ["confirmar", "manter_na_fila"])
    conferir_resposta([repetido], ["confirmar", "manter_na_fila"])
    conferir_resposta([aplicado], ["manter_na_fila", "manter_na_fila"], ok=False)
    conferir_resposta([aplicado, repetido], [], erro="id alheio ao lote ou repetido")
    conferir_resposta([{"id": "outro-lote", "situacao": "aplicado"}], [], erro="id alheio ao lote ou repetido")
    pedido["lote_id"] = "K7MQ3TW4XA-b-000119"
    lote.write_text(json.dumps(pedido), encoding="utf-8")
    resposta.write_text(json.dumps({"ok": True, "dados": {"resultados": [repetido]}}), encoding="utf-8")
    falha = subprocess.run(
        [leitor, "-conferir-lote", lote, "-resposta-lote", resposta, "-prever-reenvio"],
        text=True,
        capture_output=True,
    )
    conferir(falha.returncode != 0 and not falha.stdout and "primeiro registro" in falha.stderr, falha.stderr)


def validar_fila_offline(leitor, diretorio, pedido):
    fila = diretorio / "fila-offline" / "fila.json"
    lote = diretorio / "lote-fila.json"
    resposta = diretorio / "resposta-fila.json"
    base = [leitor, "-fila-offline", fila]
    conta = ("-conta-fila", "conta-de-teste")
    primeiro = pedido["registros"][0]
    segundo = {**primeiro, "id": "K7MQ3TW4XA-000121", "pos_bp": primeiro["pos_bp"] + 1}
    terceiro = {**primeiro, "id": "K7MQ3TW4XA-000122", "pos_bp": primeiro["pos_bp"] + 2}
    inicial = {"lote_id": pedido["lote_id"], "registros": [primeiro, segundo]}

    def gravar(arquivo, dados):
        arquivo.write_text(json.dumps(dados), encoding="utf-8")

    def executar(*argumentos):
        return json.loads(subprocess.check_output([*base, *conta, *argumentos], text=True))

    def falhar(*argumentos):
        antes = fila.read_bytes()
        processo = subprocess.run([*base, *argumentos], text=True, capture_output=True)
        conferir(processo.returncode != 0 and not processo.stdout, str(processo))
        conferir(fila.read_bytes() == antes, "uma operação inválida alterou a fila")

    conferir(executar() == {"registros": []} and not fila.exists(), "a leitura criou uma fila vazia")
    gravar(lote, inicial)
    comando = [*base, *conta, "-adicionar-lote", lote]
    with subprocess.Popen(comando, stdout=subprocess.PIPE, text=True) as concorrente:
        conferir(executar("-adicionar-lote", lote) == inicial, "lote inicial divergente")
        saida, _ = concorrente.communicate()
        conferir(concorrente.returncode == 0 and json.loads(saida) == inicial, "importação concorrente divergente")
    conferir(executar() == inicial, "a fila reaberta alterou o lote")
    falhar("-conta-fila", "outra-conta")

    gravar(lote, {**inicial, "registros": [{**primeiro, "pos_bp": 0}]})
    falhar(*conta, "-adicionar-lote", lote)
    gravar(lote, {"lote_id": "K7MQ3TW4XA-b-000122", "registros": [terceiro]})
    executar("-adicionar-lote", lote)

    gravar(lote, inicial)
    gravar(resposta, {"ok": True, "dados": {"resultados": [{"id": "outro-lote", "situacao": "aplicado"}]}})
    falhar(*conta, "-conferir-lote", lote, "-resposta-lote", resposta)
    gravar(resposta, {"ok": True, "dados": {"resultados": [{"id": primeiro["id"], "situacao": "ja_aplicado"}]}})
    restou = {"lote_id": "K7MQ3TW4XA-b-000121", "registros": [segundo, terceiro]}
    conferir(executar("-conferir-lote", lote, "-resposta-lote", resposta) == restou, "resposta parcial incorreta")
    antes = fila.read_bytes()
    conferir(executar("-conferir-lote", lote, "-resposta-lote", resposta) == restou, "repetir o ACK alterou a fila")
    conferir(fila.read_bytes() == antes and executar() == restou, "a fila reaberta alterou registros pendentes")
    falhar(*conta, "-adicionar-lote", lote)
    gravar(lote, restou)
    gravar(resposta, {"ok": True, "dados": {"resultados": [
        {"id": segundo["id"], "situacao": "confirmado"}, {"id": terceiro["id"], "situacao": "aplicado"},
    ]}})
    conferir(executar("-conferir-lote", lote, "-resposta-lote", resposta) == {"registros": []}, "a fila não esvaziou")
    conferir(json.loads(fila.read_text(encoding="utf-8"))["seq_max"] == 122, "a fila vazia perdeu a sequência")
    falhar(*conta, "-adicionar-lote", lote)


def validar_captura(leitor, diretorio, epub):
    dados = diretorio / "posicoes-captura"
    fila = diretorio / "captura" / "fila.json"
    opcoes_fila = [leitor, "-fila-offline", fila, "-conta-fila", "conta-de-teste"]
    lote = diretorio / "lote-capturado.json"
    resposta = diretorio / "confirmacao-captura.json"

    def ler(comandos):
        subprocess.run(
            [
                *opcoes_fila, "-capturar-progresso", "-aparelho-fila", "K7MQ3TW4XA",
                "-epub", epub, "-data", dados, "-preview", diretorio / "captura.png",
            ],
            input=comandos,
            text=True,
            capture_output=True,
            check=True,
        )

    def pendentes():
        return json.loads(subprocess.check_output(opcoes_fila, text=True))

    def conferir_posicao(registro):
        info = json.loads(subprocess.check_output([leitor, "-epub-info", "-epub", epub, "-data", dados], text=True))
        conferir(registro["pos_bp"] == info["progresso_local_bp"], f"captura divergente da âncora: {registro}")
        conferir(registro["chave_livro"] == "sha256:" + info["sha256_arquivo"], f"chave da captura divergente: {registro}")

    ler("open\nnext\nsleep\nhome\nexit\n")
    primeira = pendentes()["registros"]
    conferir([item["id"] for item in primeira] == ["K7MQ3TW4XA-000001"], str(primeira))
    conferir_posicao(primeira[0])
    antes = fila.read_bytes()
    ler("open\nexit\n")
    conferir(fila.read_bytes() == antes, "reabrir no mesmo ponto duplicou a captura")

    ler("open\nnext\nhome\nexit\n")
    segundas = pendentes()
    conferir([item["id"] for item in segundas["registros"]] == ["K7MQ3TW4XA-000001", "K7MQ3TW4XA-000002"], str(segundas))
    conferir_posicao(segundas["registros"][1])
    lote.write_text(json.dumps(segundas), encoding="utf-8")
    retorno = {"ok": True, "dados": {"resultados": [
        {"id": item["id"], "situacao": "aplicado"} for item in segundas["registros"]
    ]}}
    resposta.write_text(json.dumps(retorno), encoding="utf-8")
    vazio = json.loads(subprocess.check_output([*opcoes_fila, "-conferir-lote", lote, "-resposta-lote", resposta], text=True))
    conferir(vazio == {"registros": []}, str(vazio))
    ler("open\nexit\n")
    conferir(pendentes() == vazio, "a confirmação apagou a memória da última captura")

    ler("open\nprevious\nexit\n")
    recuo = pendentes()["registros"]
    conferir([item["id"] for item in recuo] == ["K7MQ3TW4XA-000003"], str(recuo))
    conferir(recuo[0]["pos_bp"] == primeira[0]["pos_bp"], "o encerramento perdeu o novo progresso")
    conferir_posicao(recuo[0])


def validar_captura_sem_pareamento(leitor, diretorio, epub):
    dados = diretorio / "posicoes-sem-pareamento"
    argumentos = [
        leitor, "-epub", epub, "-library", diretorio / "biblioteca-sem-pareamento",
        "-data", dados, "-preview", diretorio / "sem-pareamento.png",
    ]
    subprocess.run(argumentos, input="open\nnext\nhome\nexit\n", text=True, check=True)
    pasta = dados / "integracao"
    estado = json.loads((pasta / "estado.json").read_text(encoding="utf-8"))
    aparelho = estado["aparelho_id"]
    fila = json.loads((pasta / f"fila-{aparelho}.json").read_text(encoding="utf-8"))
    parcial = json.loads(subprocess.check_output(
        [leitor, "-epub-info", "-epub", epub, "-data", dados], text=True,
    ))["chave_koreader_md5p"]
    conferir("token" not in estado and fila["conta_ref"] == "", "captura dependeu do pareamento")
    registros = fila["registros"]
    conferir(len(registros) == 1 and registros[0]["chave_livro"] == parcial, "a fila não guardou a impressão parcial")
    conferir(registros[0]["id"] == f"{aparelho}-000001", "a fila local não reservou o ID do primeiro registro")
    print("OK: Biblioteca captura na fila do aparelho sem conta nem servidor configurados")


def validar_botao_sincronizar(leitor, diretorio, epub):
    script = Path(__file__).with_name("servidor_progresso.py")
    fila = diretorio / "sincronizar" / "fila.json"
    opcoes_fila = [leitor, "-fila-offline", fila, "-conta-fila", "conta-de-teste"]
    dados = diretorio / "posicoes-sincronizar"
    with subprocess.Popen(
        [sys.executable, script, "--porta", "0", "--interromper-primeira-resposta"],
        stdout=subprocess.PIPE,
        text=True,
    ) as servidor:
        try:
            url = servidor.stdout.readline().strip()
            conferir(url.startswith("http://127.0.0.1:"), "o servidor de teste não criou o endereço local")
            argumentos = [
                *opcoes_fila, "-capturar-progresso", "-aparelho-fila", "K7MQ3TW4XA",
                "-epub", epub, "-library", diretorio / "biblioteca-sincronizar", "-data", dados,
                "-preview", diretorio / "sincronizar.png", "-servidor-teste", url,
            ]
            primeira = subprocess.run(
                argumentos, input="open\nnext\nhome\nsettings\nsync\nexit\n",
                text=True, capture_output=True, check=True,
            )
            conferir("sincronizar com servidor de teste:" in primeira.stderr, "a queda de conexão não foi detectada")
            pendente = json.loads(subprocess.check_output(opcoes_fila, text=True))["registros"]
            conferir(len(pendente) == 1, "a queda de conexão retirou o progresso da fila")
            antes = {p.name: p.read_bytes() for p in dados.iterdir()}
            subprocess.run(argumentos, input="settings\nsync\nexit\n", text=True, capture_output=True, check=True)
            conferir(json.loads(subprocess.check_output(opcoes_fila, text=True)) == {"registros": []}, "o reenvio não foi confirmado")
            conferir({p.name: p.read_bytes() for p in dados.iterdir()} == antes, "Sincronizar alterou as posições")
        finally:
            servidor.terminate()
            eventos, _ = servidor.communicate(timeout=5)
    eventos = [json.loads(linha) for linha in eventos.splitlines()]
    registro = pendente[0]["id"]
    conferir(eventos == [[{"id": registro, "situacao": "aplicado"}], [{"id": registro, "situacao": "ja_aplicado"}]], str(eventos))


def validar(leitor, diretorio, lua, http):
    livros = gerar_livros(diretorio)
    posicoes = diretorio / "posicoes"
    consulta = diretorio / "consulta.json"

    def executar(epub, *argumentos, entrada=None, sucesso=True):
        return subprocess.run(
            [leitor, "-epub", epub, "-data", posicoes, *argumentos],
            input=entrada,
            text=True,
            capture_output=True,
            check=sucesso,
        )

    def arquivos_de_posicao():
        return {arquivo.name: arquivo.read_bytes() for arquivo in posicoes.iterdir()}

    contexto_lote = diretorio / "contexto-lote.json"
    contexto = {"aparelho_id": "K7MQ3TW4XA", "seq": 120, "criado_em": "2026-12-12T11:20:00-03:00"}
    contexto_lote.write_text(json.dumps(contexto), encoding="utf-8")
    argumentos_lote = ("-epub-info", "-lote-progresso", contexto_lote)
    falha = executar(livros[0], *argumentos_lote, sucesso=False)
    conferir(falha.returncode != 0 and not falha.stdout, "o lote aceitou EPUB sem posição")
    conferir("requer uma posição salva" in falha.stderr, falha.stderr)
    conferir(not posicoes.exists(), "o lote criou o diretório de posições")

    executar(livros[0], "-preview", diretorio / "inicio.png", entrada="open\nexit\n")
    inicio = json.loads(executar(livros[0], *argumentos_lote).stdout)
    conferir(inicio["registros"][0]["pos_bp"] == 0, f"lote da primeira página inesperado: {inicio}")

    originais = []
    for epub in livros:
        executar(epub, "-preview", diretorio / f"{epub.stem}.png", entrada="open\nnext\nexit\n")
        info = json.loads(executar(epub, "-epub-info").stdout)
        conferir(info["progresso_local_bp"] > 0, f"posição de teste ausente em {epub.name}")
        originais.append(info)
    salvos = arquivos_de_posicao()
    conferir(len(salvos) == len(livros), "as posições dos EPUBs de teste precisam ser independentes")

    def gravar_resposta(entradas):
        consulta.write_text(json.dumps({"ok": True, "dados": {"livros": entradas}}), encoding="utf-8")

    for legado, campo in ((False, "pos_bp"), (True, "posicao_bp")):
        if legado:
            chaves_esperadas = [info["chave_koreader_md5p"] for info in originais]
            modo = ("-consulta-md5p",)
        else:
            chaves_esperadas = ["sha256:" + info["sha256_arquivo"] for info in originais]
            modo = ()
        chaves = []
        for epub, esperada in zip(livros, chaves_esperadas):
            pedido = json.loads(executar(epub, "-epub-info", "-requisicao-progresso", *modo).stdout)
            conferir(pedido == {"chaves": [esperada]}, f"requisição inesperada: {pedido}")
            chaves.extend(pedido["chaves"])
        argumentos = ("-epub-info", "-consulta-progresso", consulta, *modo)
        conferir(chaves[0] != chaves[1], f"chaves de teste repetidas no modo {campo}")
        conhecido = {
            "chave_livro": chaves[0],
            "conhecido": True,
            campo: 10000,
            "confirmacao_pendente": False,
        }
        desconhecido = {"chave_livro": chaves[1], "conhecido": False}
        gravar_resposta([desconhecido, conhecido])
        atual = json.loads(executar(livros[0], *argumentos).stdout)
        conferir(atual["acao_progresso"] == "avancar_para_remoto", f"avanço: {atual}")
        conferir(atual["pagina_alvo_wing"] == atual["paginas_wing"], f"página final: {atual}")
        atual = json.loads(executar(livros[1], *argumentos).stdout)
        conferir(atual["acao_progresso"] == "livro_desconhecido", f"livro desconhecido: {atual}")
        conferir("pagina_alvo_wing" not in atual, f"alvo para livro desconhecido: {atual}")

        conhecido["confirmacao_pendente"] = True
        gravar_resposta([desconhecido, conhecido])
        atual = json.loads(executar(livros[0], *argumentos).stdout)
        conferir(atual["acao_progresso"] == "aguardar_confirmacao", f"confirmação: {atual}")
        conferir(atual["progresso_local_bp"] == originais[0]["progresso_local_bp"], f"posição local: {atual}")

        gravar_resposta([desconhecido])
        falha = executar(livros[0], *argumentos, sucesso=False)
        conferir(falha.returncode != 0 and not falha.stdout, "a consulta aceitou a chave de outro livro")
        conferir("não contém a chave" in falha.stderr, falha.stderr)

    falha = executar(livros[0], "-epub-info", "-requisicao-progresso", "-pos-bp", "0", sucesso=False)
    conferir(falha.returncode != 0 and not falha.stdout, "a CLI misturou a requisição com a prévia")

    lote = executar(livros[0], *argumentos_lote).stdout
    esperado = {
        "lote_id": "K7MQ3TW4XA-b-000120",
        "registros": [{
            "id": "K7MQ3TW4XA-000120",
            "tipo": "progresso",
            "chave_livro": "sha256:" + originais[0]["sha256_arquivo"],
            "criado_em": "2026-12-12T14:20:00Z",
            "pos_bp": originais[0]["progresso_local_bp"],
        }],
    }
    conferir(json.loads(lote) == esperado, f"lote de teste inesperado: {lote}")
    conferir(executar(livros[0], *argumentos_lote).stdout == lote, "o mesmo contexto mudou o lote")
    if lua:
        pedido = json.loads(lote)
        registro = pedido["registros"][0]
        plugin = Path(__file__).resolve().parents[2] / "plugin"
        subprocess.run(
            [
                lua, "spec/fila.lua", registro["chave_livro"], str(registro["pos_bp"]),
                registro["criado_em"], registro["id"], pedido["lote_id"],
            ],
            cwd=plugin,
            check=True,
        )
    contexto["seq"] = 0
    contexto_lote.write_text(json.dumps(contexto), encoding="utf-8")
    falha = executar(livros[0], *argumentos_lote, sucesso=False)
    conferir(falha.returncode != 0 and not falha.stdout, "o lote aceitou seq igual a zero")
    conferir("seq positiva" in falha.stderr, falha.stderr)
    validar_resposta_lote(leitor, diretorio, json.loads(lote))
    validar_fila_offline(leitor, diretorio, json.loads(lote))
    validar_captura(leitor, diretorio, livros[0])
    validar_captura_sem_pareamento(leitor, diretorio, livros[0])
    if http:
        validar_botao_sincronizar(leitor, diretorio, livros[0])
        print("OK: botão Sincronizar, resposta interrompida, reenvio do mesmo ID e posições intactas")
    conferir(arquivos_de_posicao() == salvos, "a prova alterou os arquivos de posição")
    print("OK: requisição e resposta CLI por SHA-256 e md5p, confirmação, chave ausente e posições intactas")
    print("OK: lote de progresso derivado da âncora, reenvio idêntico e contexto inválido rejeitado")
    print("OK: resposta do lote por id, confirmação, retenção, rejeição definitiva e JSONs intactos")
    print("OK: reenvio preserva os registros e os IDs e usa a sequência do primeiro pendente")
    print("OK: fila offline persistente, importação concorrente, isolamento de conta e ACK parcial")
    print("OK: captura em descanso, Biblioteca e encerramento, deduplicação após confirmação e sequência preservada")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("leitor", type=Path, help="executável do FlipKin Reader compilado para a máquina local")
    parser.add_argument("--lua", help="executável Lua para repetir a prova na fila do plugin")
    parser.add_argument("--http", action="store_true", help="testa o botão Sincronizar com um servidor HTTP local")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="flipkin-consulta-") as temporario:
        validar(args.leitor.resolve(), Path(temporario), args.lua, args.http)
