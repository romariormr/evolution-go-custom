## v0.20.5

### Chatwoot
- **Edição de mensagem no formato novo do WhatsApp**: o texto editado chega cifrado e era ignorado. Agora é aberto e aparece no Chatwoot, no webhook e no histórico como uma edição comum. Se não for possível abrir, a conversa mostra um aviso.

# Evolution GO - Changelog

## v0.20.4

### Chatwoot
- **Reconexão não abre mais conversa**: a cada queda de rede ou reinício, a inbox recebia uma conversa "Gerador de QR" com o texto `cw.inbox.connected`. Agora o aviso de conectado só sai depois que um QR code postado no Chatwoot é lido.
- Os avisos da conversa de status saem em português, no lugar dos códigos `qrgeneratedsuccesfully`, `scanqr` e `cw.inbox.connected`, e cada QR code gera uma mensagem em vez de duas.
- **Vídeo redondo, localização e contato** enviados pelo cliente agora aparecem na conversa. A localização vem com link do mapa e o contato com os telefones.
- **Mensagem editada** entra na conversa como `[editada] <novo texto>`.
- Quando o arquivo recebido não pode ser baixado, a conversa mostra a legenda e um aviso, em vez de nada.
- O envio de anexos ao Chatwoot espera até 2 minutos (antes 15 s), o que evita arquivos grandes repetidos.
- Mensagens recebidas também gravam `source_id` `WAID:<id>`, como as enviadas.

## v0.20.3

### Chatwoot
- **Mensagem não entra repetida**: quando a primeira tentativa não pode ser decifrada, o WhatsApp entrega a mesma mensagem duas vezes (reenvio do remetente e cópia do celular). A segunda, com o mesmo ID, agora é descartada, tanto nas recebidas quanto nas enviadas pelo celular.

### Segurança
- O log do pareamento não mostra mais os dados da instância, que incluíam o token.

## v0.20.2

### Chatwoot
- **Contato antigo é reconhecido**: antes de criar, procura o contato pelo telefone, pelo mesmo celular brasileiro com ou sem o nono dígito, pelo JID e pelo LID. Quem já está na inbox tem preferência. Antes, um cadastro escrito de outro jeito abria um segundo contato e separava o histórico, ou a mensagem não entrava (JID igual com telefone diferente).

## v0.20.1

### Chatwoot
- **Menu com botões ou lista**: mensagem do Chatwoot com `content_type: input_select` (criada por API ou bot) chega ao WhatsApp com opções clicáveis: botões até 3 itens, lista de 4 a 10. Acima disso, ou se o WhatsApp recusar, vai como texto numerado. Sai sem a assinatura do agente.
- **Clique aparece no Chatwoot**: o toque num botão ou item de lista entra na conversa como mensagem do contato. Antes só texto digitado chegava.

## v0.20.0

### Chatwoot
- **Usar uma inbox que já existe**: novo campo `inboxId` em `POST /instance/chatwoot/{instanceId}` (e "Inbox ID" no Manager). A inbox precisa ser do tipo API; id inexistente ou de outro tipo é recusado sem alterar a configuração. Vazio continua criando uma nova.
- **Histórico numa conversa só**: na primeira mensagem de um contato, continua na conversa mais recente que ele já tem naquela inbox, em vez de abrir outra.
- **Entregue, lida e falha**: os recibos do WhatsApp atualizam o status da mensagem do agente no Chatwoot. Se o envio não sai, a mensagem aparece como falha, com o motivo. Não vale para grupos.
- **Todos os anexos são enviados** (antes só o primeiro). Texto junto com áudio sai em mensagem própria, porque áudio não tem legenda no WhatsApp.
- **Envio em segundo plano**: o webhook responde na hora e as respostas saem em ordem por conversa. O Chatwoot espera só 5 segundos e marcava como falha mensagens que ainda estavam sendo enviadas.
- **Conversa iniciada pelo agente**: a segunda mensagem falhava com "não tem WhatsApp", porque o contato ficava gravado pelo LID como se fosse telefone. Vínculos já gravados assim também voltam a funcionar.
- **Webhook com segredo**: com `CHATWOOT_WEBHOOK_SECRET` definido, salvar a configuração grava na inbox o endereço já com `?token=`. Quem definir a variável precisa salvar de novo a configuração do Chatwoot de cada instância.

## v0.19.2

- **Pausa da resposta automática com LID**: o envio por `/send/*` costuma voltar com o chat em `@lid`, e a pausa ficava gravada só pelo LID. Agora pausa, consulta e `/resume` usam as duas formas do contato (telefone e LID, pelo mapa do whatsmeow), então `resume` pelo número tira também a pausa gravada pelo LID.
- Consultas sem resultado (pausa, cooldown, restriction) não aparecem mais como `record not found` no log.

## v0.19.1

- **Swagger** (`/swagger/index.html`, botão "Swagger" do Manager): novos endpoints da resposta automática (`/instance/autoreply/{instanceId}/pauses`, `/pause`, `/resume`, tag "Auto Reply") e `GET /instance/restriction/{instanceId}`; a descrição geral explica a assinatura HMAC dos webhooks, o evento `AccountRestriction` e a pausa por humano.
- `GET /instance/restriction` sem aviso gravado não devolve mais `updatedAt: 0001-01-01`.

## v0.19.0

### Resposta automática: pausa quando um humano responde
- Quando alguém responde o contato **pelo celular / WhatsApp Web** ou **pela API** (`/send/*`), a resposta automática fica calada para aquele contato por `AUTOREPLY_HUMAN_PAUSE_MINUTES` (padrão 60; `0` desliga a pausa automática). `AUTOREPLY_PAUSE_ON_API=false` faz só o celular contar. Campanhas, agendamentos e a própria resposta automática não pausam.
- A pausa nunca encurta uma pausa maior já existente. Vale para o número com ou sem o nono dígito e para o LID do contato. Fica no banco (`auto_reply_pauses`), então sobrevive a reinício.
- Endpoints (apikey da instância):
  - `GET /instance/autoreply/:instanceId/pauses` — pausas ativas.
  - `POST /instance/autoreply/:instanceId/pause` — `{"number": "5511999999999", "minutes": 120}` (`minutes` opcional: padrão = pausa humana; máx. 1 ano). `number` aceita JID.
  - `POST /instance/autoreply/:instanceId/resume` — `{"number": "..."}`.

### Webhooks assinados (HMAC)
- Com `WEBHOOK_HMAC_SECRET` definido, toda entrega de webhook (inclusive reenvio e teste) leva `X-Webhook-Timestamp` (Unix, segundos) e `X-Webhook-Signature: sha256=<hex>`, onde a assinatura é `HMAC-SHA256(segredo, timestamp + "." + corpo cru)`. O destino recalcula, compara em tempo constante e recusa timestamp velho (ex.: > 5 min). Sem o env, nada muda.

### Aviso de restrição da conta
- O WhatsApp avisa quando limita a conta a abrir conversas novas ("reachout timelock", o "shadow-ban" de quem dispara demais). Agora isso vira o webhook **`AccountRestriction`** (grupo `CONNECTION`): `{"active": true, "enforcementType": "...", "endsAt": "2026-12-04T15:00:00Z", "endsAtUnix": 1796396400}`.
- `GET /instance/restriction/:instanceId` devolve o último aviso (gravado em `instance_restrictions`). Restrição com `endsAt` já passado volta como `active: false`. O WhatsApp só avisa — não há consulta sob demanda —, então sem aviso a resposta é `active: false`.

## v0.18.1

Formato real da **figurinha com som**, capturado de um celular no HML: a mensagem chega embrulhada em `audioStickerMessage → message → stickerMessage`, com o áudio (Opus) dentro da figurinha e `messageSecret` no contexto.

- **Recebimento:** antes caía como tipo desconhecido ("other"), sem mídia. Agora a figurinha é desembrulhada e tratada como figurinha (webhook, Chatwoot, histórico, download). O áudio é baixado à parte: `stickerAudioUrl` (MinIO) ou `stickerAudioBase64`, mais `stickerAudioSeconds`, no `Message` do webhook.
- **Histórico:** novos tipos `sticker_audio` e `sticker_animated` (o conteúdo traz os emojis da figurinha).
- **Figurinha animada recebida** é guardada como WebP animado (antes virava PNG do primeiro quadro).
- **Envio com `audio`** passa a usar o mesmo embrulho dos clientes oficiais (`audioStickerMessage` + `messageSecret` + `stickerSentTS`); `emojis` também vai no campo da figurinha.

## v0.18.0

### Novidades
- **GIF** (`POST /send/media` com `"type": "gif"`): MP4 enviado como GIF animado (`gifPlayback`), em loop e sem som, como o WhatsApp mostra GIFs. `.gif` é convertido para MP4 automaticamente. Vale também para campanhas e agendamentos de mídia.
- **Figurinha animada** (`POST /send/sticker`): GIF, MP4/WebM ou WebP animado vira figurinha animada 512x512 com fundo transparente (até 8s, reduzindo qualidade até caber em 500 KB). Imagem estática continua como antes.
- **Figurinha com som** (experimental, campo `audio` em `/send/sticker`: URL, data URI ou base64): o áudio é convertido para Opus e embutido na figurinha, o recurso novo do WhatsApp (ainda em liberação gradual). Quem não tem o recurso vê a figurinha sem som.

## v0.17.9

Projeto aberto: nada específico de uma instalação fica fixo no código ou no yaml.

- **`deploy/portainer-stack.yml`: todo ajuste vira variável** com padrão (`${VAR:-padrão}`): fuso (`TZ`, padrão `America/Sao_Paulo`), retenções, histórico, limites de conexão, eventos, proteção SSRF de downloads e webhooks (`MEDIA_FETCH_*`, `WEBHOOK_*`), `WEBHOOK_URL`, `WEBHOOK_DELIVERY_LOG`, `INTERACTIVE_NODES`, entrypoint do Traefik (`TRAEFIK_ENTRYPOINT`) e limites do container (`EVOGO_MEMORY_LIMIT`, `EVOGO_CPU_LIMIT`). Quem já usa a stack não precisa mudar nada.
- **User-Agent dos downloads/webhooks configurável** (`MEDIA_FETCH_USER_AGENT`); o padrão não aponta mais para um repositório.
- Exemplos no código e no Manager sem nomes de empresa nem números reais.
- `.env.example` documenta as variáveis novas.

## v0.17.8

### Segurança
- **Webhooks com proteção contra SSRF** (mesma regra dos downloads de mídia). Loopback (`127.0.0.0/8`, `localhost`), link-local (inclui `169.254.169.254`, metadados de nuvem) e multicast são sempre bloqueados. Rede privada continua liberada (n8n interno), a não ser com `WEBHOOK_BLOCK_PRIVATE=true`; exceções em `WEBHOOK_ALLOWED_HOSTS` (host, host:porta ou CIDR). O IP é conferido na conexão (vale para redirecionamentos e DNS).
- **A resposta do destino não é mais devolvida nem gravada** no teste de webhook (`POST /instance/webhooks/:id/test`) e no log de entregas: fica só o status HTTP e o tamanho (`"N bytes"`). Antes, quem tinha só a apikey de uma instância conseguia ler serviços internos por esse caminho.
- ⚠️ Webhook apontando para `localhost`/`127.0.0.1` deixa de funcionar; libere com `WEBHOOK_ALLOWED_HOSTS` se for intencional.

### Correções
- **Histórico: a mesma pessoa virava duas conversas.** O que a API envia ia para o LID (`...@lid`) e o que chega vinha pelo telefone. Conversas 1:1 agora são gravadas sempre pelo telefone quando o LID é conhecido. (Registros antigos não são migrados.)

## v0.17.7

- **Lista (fallback e `nativeFlow: true`) voltava `405`.** Na 0.17.6 o `<native_flow>` passou a levar o nome do botão (`single_select`) e o servidor recusa; volta a ser sempre `mixed`, que é aceito.

## v0.17.6

Comparando com o WA-AKG (v1.7.1-beta.3) e o upstream evolution-go (0.7.3), e testado no HML:

- **Botões, lista e carrossel não apareciam em conversa 1:1.** O envio voltava OK, mas o WhatsApp descartava a mensagem: desde nov/2026 ele derruba mensagem interativa que leva o nó `<bot biz_bot="1">` (mesmo achado do WA-AKG, issue #112). O nó saiu do padrão; `INTERACTIVE_NODES=bot` volta a incluir.
- **Lista clássica recusada (`server returned error 405`)** agora é reenviada automaticamente no formato atual (`single_select`).
- **`/user/info` e `/user/avatar` expiravam** (`info query timed out`, 75s) para números de telefone: o WhatsApp não responde mais essas consultas pelo telefone, só pelo LID. O número é convertido para o LID antes (mapa local ou `IsOnWhatsApp`). A resposta de `/user/info` continua indexada pelo número pedido, com o LID no campo `LID`.

Obs.: o log de entregas de webhook grava só falhas por padrão (`WEBHOOK_DELIVERY_LOG=failures`); para gravar todas, use `all`.

## v0.17.5

Achados do teste ponta a ponta no HML (celular real):

- **Figurinhas de verdade** (`POST /send/sticker`): a imagem agora é centralizada num quadrado **512x512 com fundo transparente**, sem distorcer (antes saía no tamanho original, esticada). Aceita **URL, data URI ou base64 puro**; PNG, JPG, WebP e GIF (1º quadro). Novos campos opcionais `packName`, `packPublisher` e `emojis` (até 3), gravados no EXIF que o WhatsApp mostra. Qualidade reduzida automaticamente para ficar perto de 100 KB.
- **Álbum** (`POST /send/album`) falhava sempre com `invalid messageType: AlbumMessage`. Corrigido.
- **Webhooks extras** adicionados/removidos em `/instance/webhooks/:id` só passavam a valer depois de reconectar a instância (o cliente em execução guardava a lista antiga). Agora valem na hora.
- **Votos de enquete** em conversas com LID davam `failed to decrypt poll vote: message authentication failed`. Agora tenta também com o identificador alternativo (LID ↔ telefone).
- **Download de mídia por URL** manda um User-Agent identificado. Sites como a Wikimedia recusavam (HTTP 403) o padrão do Go.

## v0.17.4

- **Primeiro acesso explicado na tela de login.** Em instalação nova (único usuário é o `admin` ainda com a senha inicial), o login mostra um aviso: usuário `admin` (já preenchido) e senha = valor da `GLOBAL_API_KEY` do deploy (Portainer → Stacks → Environment variables, ou `.env`). `GET /access/branding` passa a devolver `firstAccess` (só um booleano; some depois da troca de senha).
- **URL da API não fica mais exposta ao autopreenchimento.** No modo usuário e senha ela vem preenchida com o endereço da página e aparece só como "Servidor: … alterar". O gerenciador de senhas do navegador preenchia `admin` nesse campo e o login falhava com "Erro desconhecido". Agora a URL é validada antes de enviar, com mensagem clara se estiver errada.
- Texto do modo legado deixa claro que é acesso de emergência com a chave mestra e não identifica quem entrou.

## v0.17.3

- **Logo do Manager servida pelo próprio app** (`GET /access/branding/logo/:file`, pública). Antes a URL salva era a do MinIO (`http://minio:9000/...`), que o navegador não alcança quando o `MINIO_ENDPOINT` é interno — a logo aparecia quebrada. Só aceita nomes gerados pelo upload; SVG sai com CSP `sandbox` e `nosniff` (não executa script na origem do app). Logos já salvas com URL antiga continuam como estão; para trocar, suba de novo em Administração → Configurações.

## v0.17.2

Mais vazamentos de dados no log do container (stdout), achados no HML:

- **Código do QR** era impresso com `fmt.Println("QR code: ...")` a cada QR gerado — quem lia o log do container conseguia parear um celular na instância. Removido (a contagem "QR code generated #N" continua).
- **URLs assinadas do MinIO** (válidas por 7 dias, dão acesso à mídia) eram impressas a cada upload. Removido.
- **vCard completo** (nome, telefone, empresa) era impresso a cada envio de contato. Removido.
- **`[POLL DEBUG]`** com remetente de cada voto de enquete. Removido.

## v0.17.1

Ajustes achados ao validar a v0.17.0 no HML (Swarm + Traefik + Postgres compartilhado).

- **QR de pareamento não vai mais para o log.** O evento `*events.QR` caía no "Unhandled event" e era logado inteiro em WARN (os códigos de pareamento). Agora é ignorado ali (o QR continua saindo pelo canal normal/endpoint `/instance/qr`). Outros eventos não tratados passam a ser logados só pelo tipo, em DEBUG, sem o conteúdo.
- **NATS desligado não gera erro no boot.** Sem `NATS_URL` o app não tenta mais conectar em `127.0.0.1:4222` (`[ERR] Failed to connect to NATS`) e não escreve log a cada evento.
- **Stack (`deploy/portainer-stack.yml`):** `GIN_MODE=release` (some a lista de rotas `[GIN-debug]` a cada boot), `WADEBUG` configurável, redirecionamento de `/` para `/manager` no Traefik, aviso de que o bucket do MinIO precisa existir.

## v0.17.0

### Acesso ao Manager: perfis, sessões, 2FA e auditoria

- **Perfis com e-mail e senha.** O admin cria perfis só com e-mail (o e-mail vira o usuário) ou com usuário + e-mail; dá para entrar com qualquer um dos dois. Senha inicial com troca obrigatória no 1º acesso. Regras de senha: 8+ caracteres, letras e números, diferente do usuário/e-mail.
- **Admin escolhe se vê todas as instâncias.** Novo campo `seeAllInstances` (padrão ligado): desligado, o admin vê só as instâncias dos grupos dele, como um perfil comum, mas continua administrando usuários e grupos.
- **Perfis veem só as instâncias dos seus grupos** (como antes). Nova aba **Compartilhar instâncias**: escolhe a instância e marca os grupos que podem usá-la, mostrando quem é membro de cada grupo.
- **Ativar/desativar perfil.** Desativado não entra e é desconectado na hora. Proteções: não dá para desativar/rebaixar/excluir a si mesmo nem o último admin ativo.
- **Sessões guardadas no servidor** (`evogo_sessions`, só o hash do token). Logout de verdade; tela **Minha conta** lista as sessões abertas (navegador, IP, último uso) e permite encerrar; o admin vê e encerra sessões de qualquer perfil. Trocar a senha encerra as outras sessões; redefinir senha, remover 2FA, desativar ou excluir encerra todas.
  - ⚠️ **Segurança:** antes a sessão era um JWT assinado com a `GLOBAL_API_KEY` — quem tivesse a chave forjava login de admin, e não havia como derrubar sessão. Ao atualizar, **todos precisam entrar de novo uma vez**.
- **Verificação em duas etapas (2FA/TOTP)** opcional por perfil: QR code para Google/Microsoft Authenticator, Authy etc.; código não pode ser reutilizado; admin remove o 2FA de quem perdeu o celular.
- **Bloqueio contra força bruta:** 5 erros do mesmo usuário + IP em 15 min bloqueiam por 15 min (20 erros de qualquer IP bloqueiam o usuário). Vale também para o código do 2FA.
- **Auditoria** (`evogo_audit_log`, aba **Auditoria**): logins e falhas, logout, sessões encerradas, senhas, 2FA, usuários, grupos, compartilhamentos, instâncias criadas/excluídas e configurações. Retenção `AUDIT_RETENTION_DAYS` (padrão 180).
- **LDAP/AD continua opcional**, com melhorias: senha da conta de serviço **cifrada no banco** (AES-256-GCM; a antiga em texto puro é cifrada na subida) e nunca devolvida pela API; `ldap.admin_group_dn` faz membros de um grupo do AD virarem admin; e-mail do AD (`mail`) preenchido no perfil; botão **Testar login de usuário** mostra papel e grupos que a pessoa receberia; senha vazia nunca autentica (evita bind anônimo).
- Configurações aceitas só com prefixo `ldap.` e `branding.` (a lista livre de "outras configurações" saiu).

### Banco
- **`DATABASE_URL`**: um banco só para tudo; preenche `POSTGRES_AUTH_DB` e `POSTGRES_USERS_DB` quando não definidos.

### Novas variáveis
- `EVOGO_SECRET_KEY` (recomendada): chave para cifrar segredos no banco. Sem ela usa a `GLOBAL_API_KEY` — e aí trocar a `GLOBAL_API_KEY` exige redigitar a senha do LDAP e refazer o 2FA.
- `AUDIT_RETENTION_DAYS` (padrão 180).

### API (rotas novas em `/access`)
`POST /login/2fa` · `GET|DELETE /me/sessions[/:id]` · `POST /me/2fa/setup|enable|disable` · `PUT /admin/users/:id` · `POST /admin/users/:id/2fa/reset` · `GET /admin/users/:id/sessions` · `DELETE /admin/sessions/:id` · `GET /admin/instances/:id/groups` · `GET /admin/audit` · `POST /admin/settings/ldap/test-user`. O `POST /login` aceita usuário ou e-mail e, com 2FA, responde `{twoFactorRequired, challenge}`.

## v0.16.42

### Fixes
- **Versão padrão do cliente WhatsApp desatualizada.** Sem `WHATSAPP_VERSION_*` no ambiente, o fallback era `2.3000.1044362777` (julho), na faixa que o WhatsApp recusa com `Client outdated (405)` desde 02/11. Agora é `2.3000.1048844063`, a validada em produção. (Quem já define as variáveis não é afetado.)

### Deploy
- **`deploy/portainer-stack.yml` reescrito:** um banco só (`DB_NAME`) para sessões e dados via âncora YAML; limites de pool; `update_config`/`rollback_config` com `stop-first` (nunca duas cópias com as mesmas sessões) e rollback automático; rotação do log do Docker (20 MB × 5); volumes com nome fixo (`evogo_data`, `evogo_logs`), independentes do nome da stack — renomear a stack não perde nada; bloco MinIO opcional; `SERVER_URL`, `TZ`, histórico e SSRF documentados.

## v0.16.41

### Fixes
- **Vazamento de conexões no Postgres a cada conexão/reconexão de instância.** O `StartClient` chamava `sqlstore.New` toda vez, abrindo um pool novo para o banco de sessões (`POSTGRES_AUTH_DB`) que nunca era fechado. Agora o processo usa um único container de sessões, montado com `sqlstore.NewWithDB` sobre o pool que o `main.go` já abre e limita (mesma correção da 0.7.3 do Evolution GO original).
- **Atualização do schema de sessões com prazo de 60s.** Se o banco aceitar TCP mas não responder, desiste em vez de travar todos os `StartClient`; a falha não fica em cache e a próxima chamada tenta de novo.
- **`POST /instance/pair` devolvia 200 com código vazio.** O erro do `PairPhone` era engolido e a instância podia nem estar conectada aguardando pareamento. Agora sobe a instância se preciso, espera o websocket (até 15s), recusa instância já pareada e devolve o erro real.
- **`GET /instance/status` dava 400 depois de um disconnect manual.** Agora responde 200 com `Connected=false`.
- **Driver `postgres` registrado explicitamente** em `pkg/config` (antes vinha de um import lateral no pacote do whatsmeow).

### Melhorias
- **whatsmeow atualizado** (`b3832c2bd1d1` de 25/09 → `19d61352436f` de 16/11): reconexão automática quando o handshake não responde, keepalive sem sobrescrever desconexões concorrentes, backoff do app state em rate-limit, mais formatos de recibo agrupado, vídeos com sidecar de streaming, nome comercial verificado no `GetUserInfo`, contagem de encaminhamentos em canais.
- **Envio em grupo só-admins é recusado antes de sair** (`CheckPermissions`) com mensagem clara, em vez de o WhatsApp descartar em silêncio.
- **Número sem WhatsApp** devolve erro claro (`o número X não tem WhatsApp`).
- **Pool de conexões configurável:** `POSTGRES_AUTH_MAX_OPEN`/`_MAX_IDLE` e `POSTGRES_USERS_MAX_OPEN`/`_MAX_IDLE` (padrão 25/5 cada).

### ⚠️ Mudança de formato (compatível)
- **Lista de bloqueados** (`/user/block`, `/user/unblock`, `/user/blocklist`) segue o formato novo do whatsmeow: `Items` (`{LID, PN, Active}`) e `AddressingMode`. O campo antigo `JIDs` **continua** vindo (número quando conhecido, senão LID), então fluxos existentes não quebram. Bloquear número sem LID no WhatsApp agora retorna erro.
- O banco de sessões ganha 1 coluna na subida (`whatsmeow_chat_settings.wasa_root_secret_id`, schema v16 do whatsmeow, marcada como compatível com v8+): voltar para a 0.16.40 continua funcionando.

## v0.16.40

### Fixes
- **Panic ao arquivar conversa.** O evento `Archive` tratava o dado bruto do evento como mapa (`postMap["data"].(map[string]interface{})`), o que dava panic a cada conversa arquivada/desarquivada (o whatsmeow recuperava, mas enchia o log com stack trace) e o evento `Archive` nunca era enviado ao webhook. Agora o webhook recebe `JID`, `Timestamp`, `Action` e `FromFullSync`.

## v0.16.39

### Features
- **Comunidades: consulta.** Antes só dava para criar e vincular/desvincular grupos.
  - `GET /community/list`: comunidades das quais a instância participa (JID, nome, descrição, participantes, data de criação e se a instância é admin).
  - `POST /community/info` `{communityJid}`: detalhes da comunidade com os grupos vinculados e o **grupo de avisos** (`announcementJid`) — para mandar aviso, use os `/send/*` normais com esse JID.
  - `POST /community/participants` `{communityJid}`: participantes de todos os grupos da comunidade.
  - `communityJid` aceita só o número (vira `@g.us`).

### Fixes
- `/community/add` e `/community/remove` devolviam listas erradas: um grupo que falhava aparecia em `success` também, e `success` recebia o conteúdo de `failed`. Agora cada grupo cai só na lista certa.

## v0.16.38

### Segurança
- **Proteção contra SSRF nos downloads por URL** (novo pacote `pkg/safefetch`). Mídia por URL, foto de grupo/perfil, prévia de link, cards do carrossel, status com mídia e anexos do Chatwoot passam a ser baixados por um cliente que só aceita http/https e **sempre bloqueia** loopback, link-local (inclui o endereço de metadados de nuvem 169.254.169.254), 0.0.0.0 e multicast. O IP é conferido na hora de conectar, inclusive depois de redirecionamentos (sem brecha de troca de DNS).
- Redes privadas (10/8, 172.16/12, 192.168/16, 100.64/10) continuam liberadas por padrão — fluxos internos (n8n, MinIO) mandam mídia por URL interna — e cada acesso é registrado no log (`[SAFEFETCH]`). Para bloquear: `MEDIA_FETCH_BLOCK_PRIVATE=true` + exceções em `MEDIA_FETCH_ALLOWED_HOSTS` (host, host:porta ou CIDR).
- Downloads agora têm timeout (`MEDIA_FETCH_TIMEOUT_SEC`, padrão 120) e tamanho máximo (`MEDIA_FETCH_MAX_MB`, padrão 100); antes um link podia prender a requisição ou estourar a memória. Mídia por URL com HTTP de erro (404 etc.) falha com mensagem clara em vez de enviar a página de erro como arquivo.

### Features
- **Envio de álbum** — `POST /send/album`: de 2 a 30 imagens/vídeos (URL ou data URI) agrupados numa única bolha, com legenda por item. Todas as mídias são baixadas e enviadas ao WhatsApp antes de a mensagem sair (uma URL quebrada não deixa álbum pela metade).
- **Lista "native flow"** — `nativeFlow: true` em `/send/list` envia a lista como gaveta `single_select` (formato dos clientes atuais) em vez do `ListMessage` antigo.
- **Botões/listas/carrossel com os nós completos do WhatsApp Business**: `<biz>` com `actual_actors`/`host_storage`/`privacy_mode_ts` e `<quality_control>`, mais `<bot biz_bot="1">` em conversa 1:1 (mesmo formato do WA-AKG v1.7 e dos clientes oficiais), para renderizar melhor no iOS e no WhatsApp Web. `INTERACTIVE_NODES=legacy` volta ao formato anterior.
- Histórico registra a âncora do álbum como tipo `album`.

## v0.16.37

### Features
- **Histórico importa o que já existe no celular.** O lote de histórico que o WhatsApp manda ao parear (e o pedido sob demanda `POST /chat/history-sync`) agora entra no `message_history`, com tipo, texto/legenda, nome de arquivo e status de entrega das enviadas. Mídia antiga não é baixada (fica o registro, sem `mediaUrl`). Mensagens já gravadas não duplicam.

## v0.16.36

### Features
- **Histórico de mensagens.** Nova tabela `message_history` (AutoMigrate): toda mensagem recebida, enviada pela API ou enviada pelo celular, por instância, com tipo, texto/legenda, URL da mídia no MinIO (quando `WEBHOOK_FILES` + MinIO estão ligados), mensagem citada e nome de arquivo. Edições e mensagens apagadas atualizam a linha original. Status de entrega das enviadas vem dos recibos e só avança: enviada → entregue → lida → ouvida.
- **Busca** por texto com o full-text do próprio Postgres (`to_tsvector('portuguese')` + índice GIN, sem extensão) e `ILIKE` para trechos/números; filtros por conversa, tipo, enviadas/recebidas e período, paginação por `before`.
- Endpoints (apikey da instância): `GET /instance/history/{id}?chat=&q=&type=&fromMe=&before=&after=&limit=`, `GET /instance/history/{id}/chats`, `GET /instance/history/{id}/message/{messageId}`.
- Env: `MESSAGE_HISTORY=off` desliga a gravação (padrão ligado); `MESSAGE_HISTORY_RETENTION_DAYS` (padrão 90). Independente do antigo `DATABASE_SAVE_MESSAGES`.
- Manager: card "Histórico de mensagens" com conversas, busca e ✓/✓✓ de entrega/leitura.

### Fixes
- **Reenvio a pedido do destinatário (retry receipt) depois de reiniciar.** O whatsmeow passa a guardar as mensagens enviadas no banco dele (`UseRetryMessageStore`) e, como reforço, o histórico guarda o proto das enviadas pela API por 7 dias (`GetMessageForRetry`). Antes, um pedido de reenvio que chegava depois de um restart ficava sem resposta e o destinatário via "Aguardando mensagem".
- Apagar instância removia as mensagens antigas (`messages`) pelo campo errado (`source`, que é o JID do chat) e não apagava nada; agora usa `instance_id` (mantendo `source` por compatibilidade). Histórico novo também é apagado junto.

## v0.16.35

### Features
- **Campanhas (disparo em massa) com acompanhamento por destinatário.** Tabelas `campaigns`, `campaign_recipients` e `campaign_optouts` (AutoMigrate). Texto ou mídia por URL, com `{{name}}` e `{{<var>}}` por destinatário; até 10.000 destinatários por campanha, deduplicados.
- Envio um por vez: pela fila anti-ban da instância **e** com intervalo aleatório próprio da campanha (padrão 3–8 s). Estado todo no banco: a campanha continua de onde parou depois de um reinício (`FOR UPDATE SKIP LOCKED`). 5 falhas seguidas pausam a campanha (ex.: instância desconectada) com o motivo em `lastError`.
- Ações: iniciar (ou `startAt` para agendar o início), pausar, cancelar (pendentes viram "pulados"), reenviar falhas, apagar.
- **Descadastro (LGPD):** quem responde SAIR / PARAR / STOP / DESCADASTRAR entra na lista de descadastro da instância, sai da fila das campanhas em andamento e é pulado nas próximas. Lista consultável e editável.
- Endpoints (apikey da instância): `GET/POST /instance/campaign/{id}`, `GET/DELETE /instance/campaign/{id}/{campaignId}`, `GET .../recipients?status=`, `POST .../start|pause|cancel|retry`; `GET/POST /instance/optout/{id}`, `DELETE /instance/optout/{id}/{number}`.
- Manager: card "Campanhas" com progresso, destinatários por status e lista de descadastrados.

### Fixes
- Apagar uma instância agora apaga também os dados dela nas features novas (log de webhook, agendamentos, respostas automáticas, campanhas, descadastros). Antes ficavam órfãos.

## v0.16.34

### Features
- **Respostas automáticas.** Regras por instância (tabelas `auto_reply_rules` e `auto_reply_cooldowns`, via AutoMigrate) com três gatilhos: `keyword` (contém / igual / começa com / regex RE2, sem diferenciar maiúsculas), `away` (fora do horário de atendimento: dias, início e fim, fuso; aceita janela que vira a meia-noite) e `welcome` (primeira mensagem do contato dentro do cooldown, padrão 24 h).
- Cada mensagem dispara no máximo uma regra (menor `priority` que casar e estiver fora do cooldown daquele contato). Resposta aceita `{{name}}` (nome do contato) e sai pela fila anti-ban.
- `skipIfAgent`: não responde se a conversa do contato no Chatwoot estiver aberta e atribuída a um agente.
- Proteções: ignora grupos, status, canais, reações/edições e mensagens com mais de 2 min (backlog da sincronização ao reconectar); no máximo uma resposta automática a cada 30 s por contato (evita loop entre dois bots).
- Endpoints (apikey da instância): `GET/POST /instance/autoreply/{id}`, `PUT/DELETE /instance/autoreply/{id}/{ruleId}`. Card "Respostas automáticas" no manager.

## v0.16.33

### Features
- **Mensagens agendadas.** Envio único (`sendAt`) ou recorrente (`cron` de 5 campos, no fuso `timezone`, padrão `America/Sao_Paulo`) de texto, link, mídia por URL, enquete, localização e contato. O corpo (`payload`) é o mesmo de `/send/<tipo>` e o envio passa pela fila anti-ban da instância. Tabela `scheduled_messages` (AutoMigrate).
- Worker a cada 15 s com `FOR UPDATE SKIP LOCKED` (seguro com mais de uma réplica). Recorrente parado por um tempo sai uma vez só e segue para a próxima ocorrência; envio único atrasado mais de 6 h não sai (vira falha). Envio único interrompido por reinício vira falha em vez de reenviar (evita mensagem em dobro). Limite de 500 agendamentos ativos por instância.
- Endpoints (apikey da instância): `GET/POST /instance/schedule/{id}`, `DELETE /instance/schedule/{id}/{scheduleId}`, `POST .../{scheduleId}/pause` e `.../resume`.
- Manager: card "Mensagens agendadas" na configuração da instância (texto ou mídia, data/hora ou cron, pausar/retomar/apagar).

## v0.16.32

### Features
- **Log de entregas de webhook.** Cada entrega de evento num webhook pode ser registrada (tabela `webhook_deliveries`, criada via AutoMigrate) com evento, URL, status (`pending`/`success`/`failed`), tentativas, código HTTP, erro, trecho da resposta (até 1 KB) e latência. Modo por env `WEBHOOK_DELIVERY_LOG`: `failures` (padrão — só grava quando falha, guardando o payload pra reenvio), `all` ou `off`. Retenção: `WEBHOOK_DELIVERY_RETENTION_DAYS` (padrão 7) e no máximo 2000 por instância, limpeza a cada 6 h.
- Endpoints (apikey da instância): `GET /instance/webhooks/{id}/deliveries?status=&limit=`, `POST /instance/webhooks/{id}/deliveries/{deliveryId}/resend` (reenvia uma entrega que falhou), `POST /instance/webhooks/{id}/test` (dispara um evento `WebhookTest` para os webhooks da instância e devolve código/latência/erro de cada um).
- Manager: card "Entregas de webhook" na configuração da instância, com filtro, botão "Testar webhook" e "Reenviar".

### Fixes
- **Webhook sem timeout.** O cliente HTTP do webhook não tinha timeout: um destino que aceitava a conexão e não respondia prendia a goroutine para sempre. Agora 15 s por tentativa.
- **Retry com espera crescente** (5 s, 15 s, 45 s, 2 min) no lugar de 30 s fixos; resposta lida no máximo 64 KB.

## v0.16.31

### Features
- **Fila anti-ban por instância.** Nova seção "Fila anti-ban" nas configurações avançadas da instância (manager e `PUT /instance/{id}/advanced-settings`). Ligada, ela conta os envios numa janela deslizante (`antiBanWindowSec`, padrão 60 s); quando a instância já mandou `antiBanLimit` mensagens (padrão 10), cada novo envio espera um atraso aleatório entre `antiBanDelayMinMs` e `antiBanDelayMaxMs` (padrão 2–6 s). Os envios da mesma instância passam um de cada vez, então rajadas (campanha, n8n em loop, vários agentes) viram um fluxo espaçado — o padrão que o WhatsApp penaliza é a saraivada. Fica no ponto único de envio (`sendService.SendMessage` + botões), então API, n8n e respostas do Chatwoot respeitam a fila. Status (`status@broadcast`) não passa por ela.
- **"Digitando…" simulado** (`antiBanTyping`): antes de mensagem de texto para contato 1:1, mostra "digitando" por um tempo proporcional ao tamanho do texto (0,8–4 s).
- Desligada por padrão — quem não liga não sente diferença de latência. Ideia portada do WA-AKG (reimplementada em Go; o original perde o estado e não simula digitação).

## v0.16.30

### Fixes
- **Mensagens enviadas pelo Evolution GO ficando em "Aguardando mensagem" no WhatsApp.** A biblioteca `whatsmeow` estava parada em 30/06/2026 (69 commits atrás) enquanto o WhatsApp Web configurado já é `2.3000.1048475797`. Nesse intervalo a Meta mudou o endereçamento e a criptografia das mensagens, e o destinatário (ou os outros aparelhos da própria conta) não conseguia abrir o que saía daqui. Atualizada para `b3832c2` (25/09/2026), que traz entre outros:
  - `send: always use LID for DMs` — mensagem direta passa a ser endereçada pelo LID, como o WhatsApp exige agora;
  - `receipt: only ack retry receipts after handling` — correção no fluxo de reenvio quando o aparelho do outro lado pede a mensagem de novo;
  - `message: handle stateless pkmsgs correctly`, `handle root secret distribute messages properly`, `appstate: save wasa root secrets` — mudanças recentes de criptografia;
  - protocolo atualizado até `v1047769893`.
- Build passa a usar **Go 1.26** (mínimo exigido pela nova whatsmeow).
- `SetProfileStatus` adaptado à nova API (`SetStatusMessage` recebe `types.SetStatusInput`).

## v0.16.29

### Fixes
- **Conversa iniciada pelo agente no Chatwoot agora sai pro WhatsApp.** Salvar um contato no Chatwoot e abrir uma conversa nova com ele não enviava nada: o `HandleAgentReply` só conhecia conversas criadas pelo próprio Evolution GO (cache `chatwoot_contact_maps`) e descartava as demais em silêncio. Agora, sem mapeamento, o destino vem do contato que o próprio webhook traz (`conversation.meta.sender`: identifier quando é um JID, senão o telefone só com dígitos). Depois do envio, a conversa é mapeada com o JID que o WhatsApp resolveu (com/sem 9º dígito), então a resposta do contato cai na mesma conversa. A conversa de status (QR/conexão) e o contato sintético dela continuam sendo ignorados.
- `MessageSender.SendText`/`SendMedia` passaram a devolver também o JID de destino resolvido (`Info.Chat`).

## v0.16.28

### Fixes
- **Webhook da inbox agora se configura sozinho, inclusive em inbox que já existe.** O `webhook_url` só era aplicado na criação da inbox, então uma inbox antiga (ou recriada à mão no Chatwoot) ficava sem o caminho de volta e **nada que o agente respondia saía pro WhatsApp**. Novo `UpdateInboxWebhook` (`PATCH /inboxes/{id}`): ao salvar a config, o webhook é apontado para este serviço — idempotente, vale para inbox nova e existente.
- **Não exige mais configurar `SERVER_URL`.** Quando a env não está definida, a URL pública é derivada da própria requisição que salvou a config (`X-Forwarded-Proto`/`X-Forwarded-Host`, ou o Host), já que o manager é acessado pelo domínio público. `SERVER_URL` continua tendo prioridade quando definida.
- **Conversa apagada no Chatwoot volta a ser criada.** O cache (`chatwoot_contact_maps`) continuava apontando para a conversa deletada, então as mensagens seguintes daquele contato sumiam para sempre. Agora um 404 do Chatwoot no envio é reconhecido (`ErrNotFound`), o cache daquele JID é invalidado (`DeleteByJid`), contato/conversa são recriados e a mensagem é reenviada — uma vez, de forma reativa (sem custo no caminho feliz).

## v0.16.27

### Fixes
Trocar ou recriar a inbox do Chatwoot deixava a maioria das conversas invisível. Eram três causas somadas:

- **Contato que já existe na conta não era reaproveitado na inbox nova.** Ao recriar a inbox, o `POST /contacts` falha (o contato já existe na conta, vinculado à inbox antiga) e o fallback só aceitava um contato que já tivesse vínculo com a inbox *atual* — resultado: `contato +55... (inbox 77) não encontrado no chatwoot após falha ao criar`, e a mensagem sumia. Agora a busca devolve o contato mesmo sem vínculo e o novo `EnsureContactInbox` cria o `contact_inbox` da inbox atual (`POST /contacts/{id}/contact_inboxes`), obtendo o `source_id` necessário para abrir a conversa.
- **Busca de contato agora casa por telefone (1:1) ou por identifier (grupo).** Antes só por telefone, então grupo (que não tem telefone) nunca era reencontrado. A query vai escapada.
- **Cache de conversa passou a ser por inbox.** `ChatwootContactMap` ganhou `InboxId`: a conversa cacheada só é reaproveitada se for da inbox atual. Sem isso, depois de trocar de inbox as mensagens continuavam indo para conversas da inbox antiga (às vezes já deletada) e não apareciam. Registros antigos têm `InboxId` vazio e são recriados uma vez, automaticamente — não é mais preciso limpar a tabela na mão.
- **`phone_number` vazio não é mais enviado** na criação de contato de grupo (o Chatwoot recusa string vazia).

## v0.16.26

### Features
- **Chatwoot: mensagens ENVIADAS pelo WhatsApp aparecem na conversa.** Antes só o que chegava era espelhado (`!IsFromMe` nas duas guardas do handler), então o que o operador respondia pelo celular não aparecia no Chatwoot — a conversa ficava pela metade. Agora mensagens `fromMe` (texto e mídia) entram na mesma conversa do contato como **`outgoing`**, via os novos `NotifyOutgoingMessage`/`NotifyOutgoingMedia`. Contato novo criado por um envio nosso também usa o nome da agenda.

### Anti-loop (duas travas, mesmo mecanismo da implementação de referência)
- Toda mensagem espelhada do WhatsApp vai para o Chatwoot com **`source_id = "WAID:<id da mensagem>"`**, e o webhook do Chatwoot **ignora** mensagens com esse prefixo — sem isso, o espelho voltaria pelo webhook e seria reenviado ao contato (loop de mensagens reais).
- Respostas que o **próprio agente** manda pelo Chatwoot têm o ID do WhatsApp registrado (`markAgentSent`, TTL 10 min) e o eco `fromMe` correspondente é descartado (`consumeAgentSent`) — senão a resposta apareceria duplicada na conversa.
- Para isso, `MessageSender.SendText`/`SendMedia` passaram a devolver o ID da mensagem no WhatsApp, e `SendTextMessage`/`SendMediaMessage` do cliente Chatwoot aceitam `source_id`.

## v0.16.25

### Features
- **Chatwoot: contato 1:1 usa o nome salvo na agenda.** Antes o contato era criado com o PushName (nome que o próprio contato define). Agora, para conversa 1:1, o Evolution GO usa o nome do contato como está na agenda do WhatsApp (`FullName` do contact store local, sincronizado), caindo pro PushName e depois pro número quando não há nome salvo. Novo helper `resolveContactName` (lê o store local, sem chamada de rede). Grupos continuam usando o assunto do grupo (`"<nome> (GRUPO)"`) e o autor de cada mensagem no corpo.

## v0.16.24

### Features
Melhorias na integração Chatwoot, aprendidas da implementação de referência (evolution-api Node):

- **#1 — Webhook da inbox auto-configurado (two-way sem config manual).** Novo env `SERVER_URL` (URL pública deste Evolution GO, ex.: `https://evolutiongo.exemplo.com`). Quando definido, o `CreateInbox` cria a inbox tipo `api` já com `webhook_url = <SERVER_URL>/instance/chatwoot/webhook/<instanceId>`, então a resposta do agente no Chatwoot volta pro WhatsApp automaticamente — sem precisar configurar o webhook na mão. Sem o env, comportamento antigo (webhook manual).
- **#2 — Nome real do grupo na conversa.** O contato do grupo no Chatwoot passa a usar o assunto real do grupo (`"<nome do grupo> (GRUPO)"`) em vez de `"Grupo <id>"`. O nome é resolvido via `GetGroupInfo` e **cacheado por (instância, grupo)** para não bater no servidor a cada mensagem (evita rate-limit/ban em tráfego alto de grupo).
- **#3 — Toggle "Ignorar Grupos" na config do Chatwoot.** Novo campo `ignoreGroups` na config (checkbox no manager, tela de Chatwoot). Marcado, as mensagens de grupo deixam de ser espelhadas no Chatwoot (1:1 continua). Filtro aplicado em `NotifyIncomingMessage`/`NotifyIncomingMedia`. A coluna `ignore_groups` é criada via AutoMigrate.

### Notes
- Para ativar o #1, defina `SERVER_URL` no ambiente do serviço e salve a config do Chatwoot novamente (a inbox é recriada/atualizada com o webhook). A verificação de segredo do webhook (`CHATWOOT_WEBHOOK_SECRET`, v0.16.18) continua válida — se usar, inclua `?token=` na URL.

## v0.16.23

### Fixes
- **Chatwoot: destrava o encaminhamento de mensagens de grupo (complemento da 0.16.22).** A 0.16.22 preparou o service pra tratar grupo (contato por identifier, sem telefone), mas as mensagens de grupo eram barradas antes disso, no handler do whatsmeow: as duas guardas que chamam o Chatwoot (texto e mídia) tinham `!evt.Info.IsGroup`, então grupo nunca chegava no `NotifyIncomingMessage`/`NotifyIncomingMedia`. Agora a guarda é `!(IsGroup && IgnoreGroups)`: grupo passa para o Chatwoot, a menos que a instância esteja com "ignorar grupos" ligado (que já corta o processamento antes, por consistência). Sem isso, a mudança da 0.16.22 não tinha efeito para grupos.

## v0.16.22

### Features
- **Chatwoot: mensagens de grupo agora aparecem como conversa.** A 0.16.20 filtrava grupo junto com canal para parar o loop de 404; mas o problema real do grupo era virar um "telefone" sintético inválido (`+120363...`). Agora `@g.us` é permitido e tratado certo: o contato do grupo é criado **por identifier (JID) + nome "Grupo <id>", sem telefone** (Chatwoot aceita contato sem phone quando há identifier), e cada mensagem entra prefixada com o autor (`Fulano: texto`) para identificar quem falou dentro da conversa do grupo. Canais (`@newsletter`) e `@broadcast`/status seguem fora (são one-way, não atendimento). `FindOrCreateContact` não faz mais busca por telefone quando o telefone está vazio (evitava match errado). Novos helpers `isGroupJID`/`groupContactName`.

## v0.16.21

### Fixes
- **Chatwoot: inbox órfã agora se auto-recupera ao salvar a config.** Se a inbox referenciada pela config (`InboxId`) foi deletada no Chatwoot, o id ficava órfão e toda criação de contato/conversa/mensagem nela dava `404 Resource could not be found` em loop — e salvar de novo não resolvia, porque a criação automática só rodava quando `InboxId` estava vazio. Agora, com `Auto Create` ligado, o `SetConfig` verifica via `GET /api/v1/accounts/{id}/inboxes/{inboxId}` se a inbox ainda existe; se retornar 404, recria a inbox e grava o novo id. Falha de rede na verificação não conta como "sumiu" (mantém a inbox atual). Novo método `Client.InboxExists`. **Correção**: reabrir as Configurações do Chatwoot da instância e clicar **Salvar Chatwoot** — a inbox é recriada e a conexão volta.

## v0.16.20

### Fixes
- **Chatwoot: canais/grupos não viram mais "contato" (para o loop de 404).** Mensagens de `@newsletter` (canais), `@g.us` (grupos) e `@broadcast`/status eram empurradas como contato 1:1 no Chatwoot — o JID virava um telefone sintético inválido (ex.: `+120363336020038705`), que o Chatwoot recusa, gerando `falha ao criar contato … 404 Resource could not be found` repetidamente e poluindo a conta. Novo guard `isChatwootContactJID` em `NotifyIncomingMessage`/`NotifyIncomingMedia`: só cria contato/conversa para JID de usuário real (`@s.whatsapp.net`/`@lid`); canal/grupo/broadcast é ignorado silenciosamente (a mensagem segue nos webhooks normais). Não altera o fluxo de conexão/aviso — esse 404 (aviso de conexão, telefone real) é config de credencial/conta do Chatwoot, tratado à parte.

## v0.16.19

### Security
Correção dos 3 achados críticos/altos de isolamento entre tenants da auditoria de segurança (commit 3f1b7e5), IDOR cross-tenant:

- **F1 (Crítica) — endpoints administrativos de `/instance/*` agora filtram por grupo.** Os 7 handlers sob `AuthAdmin` (`Info`, `Delete`, `SetProxy`, `DeleteProxy`, `ForceReconnect`, `GetLogs`, `Limits`) usavam o `:instanceId` do path sem checar se a instância pertence ao grupo do apikey. Um apikey de Grupo A conseguia ler o token completo, deletar, redirecionar proxy (MITM), forçar reconexão e ler logs de instâncias de qualquer outro grupo. Novo guard `authorizeGroupInstance`: com chave de Grupo valida via `InstanceIdsForGroups` que o alvo é do grupo (403 senão); com a chave global segue com acesso total.
- **F2 (Crítica) — rotas de instância sob `Auth` agora exigem que o `:instanceId` seja a própria instância autenticada.** 9 endpoints (`advanced-settings` GET/PUT, `webhooks` GET/POST/DELETE, `chatwoot` GET/POST/DELETE/reset-status) confiavam no id do path em vez do apikey. Qualquer apikey de uma única instância comum lia/alterava advanced-settings, cadastrava webhook espião ou lia a config do Chatwoot de qualquer outra instância. Novo guard `authorizeSameInstance`/`ensureSameInstance` compara o path com `ctx "instance"` (403 se divergir).
- **F3 (Alta) — `GET /message/status` não vaza mais mensagens de outras instâncias.** `GetMessageByID` buscava só por `message_id` (único global); agora filtra também por `instance_id`. A assinatura passou a `GetMessageByID(messageID, instanceID string)`.

## v0.16.18

### Security
- **Webhook do Chatwoot agora pode exigir segredo compartilhado.** Novo env `CHATWOOT_WEBHOOK_SECRET`: quando definido, o endpoint público `POST /instance/chatwoot/webhook/:instanceId` só aceita requisições com `?token=<segredo>` na URL (ou header `X-Webhook-Token`), comparação constant-time. Fecha os dois vetores da rota aberta: forja de mensagem em nome da instância **e** SSRF via `data_url` dos anexos (download server-side de URL arbitrária). Sem o env, o comportamento antigo é mantido (compatibilidade), mas um aviso `[SECURITY]` é logado no boot. Para ativar: definir o env e acrescentar `?token=<segredo>` na Webhook URL configurada no Chatwoot.

### Features
- **`GET /healthz`**: health check real que pinga o Postgres de auth (503 se indisponível, 200 se ok). Público e fora do gate de licença, para Traefik/Portainer detectarem instância morta de fato.

## v0.16.17

### Features
- **`POST /send/status/media` agora aceita data URI** (`data:image/...;base64,...`) no campo `url`, além de URL http(s) e do upload multipart que já existiam. Assim dá pra publicar no status um binário (ex.: imagem do MinIO) convertido em data URI, sem multipart — mesmo padrão da foto de grupo. Serve pro node expor status de mídia de forma simples.

## v0.16.16

### Fixes
- **`/send/link`: default do inline volta a 72px — restaura a nitidez da 0.16.13.** A 0.16.15 tirou o preto (teto de bytes), mas deixou o default do inline em 200px, e aí o celular renderizava o inline esticado (borrado) **em vez de buscar o HQ**. Descoberta (confirmada em produção): um inline pequeno (~72px) é insuficiente pra exibir e **força** o cliente a baixar o HQ (nítido); um inline "grande o bastante" faz o cliente se contentar com ele. Então o inline pequeno não é só fallback — é o **gatilho** do cartão HQ. Default agora é **72px**.
- `thumbInlineMax` continua como escape (clamp `[48,320]`, teto ~8 KB), mas aumentá-lo troca nitidez por render inline — o default 72 é o certo pra quase todos os casos.

### Notes
- Comportamento final: **celular nítido** (via HQ), **Desktop mais mole** (não busca o HQ, usa o inline pequeno) — igual à 0.16.13, que era a referência boa. O ganho real das 0.16.13→0.16.16 foi robustez (thumbnailBase64 no mesmo caminho do imgUrl, HQ desacoplado do decode, logs de diagnóstico).

## v0.16.15

### Fixes
- **Regressão da 0.16.14: imagem preta no celular em `/send/link`.** A 0.16.14 aumentou a miniatura inline (`JPEGThumbnail`) pra ~600px/até 60 KB tentando melhorar o Desktop. Mas o WhatsApp tem um **teto baixo** pro inline (poucos KB) — um inline grande é **rejeitado** e o cliente mostra um **retângulo preto** no lugar da imagem, ignorando até o HQ válido. Logs de produção confirmaram inline de 50–61 KB nos envios afetados. Agora o inline volta a ser pequeno: default **200px**, clampado a `[64,320]`, limitado a **~8 KB**.
- O upload HQ (`MediaLinkThumbnail`) permanece — é dele que vem a imagem nítida no cartão, buscada pelo **celular**. Confirmado nos logs que o HQ era aplicado corretamente (600x600 / 1024x1024); o problema era só o inline.

### Notes
- **Desktop continua mais mole.** O WhatsApp Desktop não busca o HQ referenciado; renderiza o inline (que é obrigatoriamente pequeno). Não há como deixar o Desktop nítido aumentando o inline sem reintroduzir o preto no celular. Celular (maioria da audiência) fica nítido via HQ.
- `thumbInlineMax` mantido, mas agora clampado a `[64,320]` e sempre sujeito ao teto de ~8 KB.

## v0.16.14

### Fixes
- **Cartão de `/send/link` saía borrado no WhatsApp Desktop.** A miniatura inline (`JPEGThumbnail`) era gerada em **72px** (nearest-neighbor) — o Desktop estica o inline até a largura do cartão em vez de buscar a HQ, então saía borrado. Agora o inline é reamostrado com qualidade (CatmullRom, `golang.org/x/image/draw`) num alvo **~600px**, qualidade 78 caindo em degraus pra caber em ~60 KB. Campo novo **`thumbInlineMax`** (default 600) pra ajustar o lado maior por requisição.
- **`thumbnailBase64` saía borrado até no celular.** O upload HQ estava **travado atrás de um `image.DecodeConfig`** separado; quando esse decode falhava na imagem enviada, o HQ era pulado em silêncio e o cliente ficava só com o inline pequeno. Agora a imagem é decodificada **uma vez** (serve pro inline e pras dimensões) e o **upload HQ não depende mais do decode** — sobe sempre; preenche width/height só se as dimensões forem conhecidas. `thumbnailBase64` e `imgUrl` seguem exatamente o **mesmo caminho** de HQ.
- Logs novos no `SendLink`: "HQ aplicado (WxH, inline N bytes)" no sucesso e aviso explícito quando a imagem não decodifica ou o upload falha — pra diagnosticar borrão/compacto sem adivinhação.

## v0.16.13

### Features
- **`/send/link` com cartão GRANDE (thumbnail HQ).** Além da miniatura inline, o servidor agora faz upload da imagem pelo caminho de mídia (`whatsmeow.MediaLinkThumbnail`) e preenche `ThumbnailDirectPath`, `MediaKey`, `ThumbnailSHA256`, `ThumbnailEncSHA256`, `MediaKeyTimestamp` e as dimensões (`ThumbnailWidth`/`ThumbnailHeight`, lidas via `image.DecodeConfig`). Com isso o WhatsApp desenha o cartão de imagem grande em vez do compacto.
  - Vale tanto pra `imgUrl` (URL/data URI) quanto pra `thumbnailBase64`.
  - **Best-effort**: se o upload ou o decode falhar, cai pro cartão compacto (miniatura inline) — a mensagem não quebra.
  - A miniatura inline (`JPEGThumbnail` pequeno) continua sendo enviada como fallback pra cliente que não busca a HQ.
  - Novo campo **`hdThumbnail`** (default `true`). `false` = só inline, sem o upload — para quem quer o caminho leve do `thumbnailBase64` sem rede extra.
- Limite de segurança: imagens acima de 5 MB não vão pela HQ (fica o inline).

## v0.16.12

### Fixes
- **`POST /send/link` não renderizava o cartão de link (saía texto puro).** Três causas no `sendLinkWithRetry`:
  1. **Miniatura crua e grande.** `JPEGThumbnail` recebia os bytes baixados inteiros (ex.: 104 KB) — o cliente WhatsApp descarta uma miniatura desse tamanho e, sem miniatura válida, não desenha o cartão. Agora a imagem passa por `gerarThumbnail` (JPEG pequeno) antes de virar `JPEGThumbnail`.
  2. **`data:` URI e base64 quebravam.** A imagem era buscada com `http.Get(imgUrl)`, que falha em `data:image/...;base64,...` → miniatura vazia. Agora usa o helper que aceita URL http(s) **e** data URI.
  3. **Scraping sobrescrevia o que o caller mandou.** `fetchLinkMetadata` rodava sempre que havia URL no texto e apagava `imgUrl`/título/descrição informados. Agora só faz scraping quando o caller não mandou nada (título, descrição e imagem todos vazios).
- **Novo campo `thumbnailBase64`** em `/send/link`: bytes JPEG da miniatura já prontos (com ou sem prefixo `data:`). Tem prioridade sobre `imgUrl` e o servidor só repassa — sem rede, sem processar imagem (encolhe apenas se vier > 200 KB, por segurança).
- **`imgUrl` agora aceita data URI** além de URL http(s).
- `PreviewType` mudou de `VIDEO` (fixo, mostrava play em cima da imagem) para `NONE`, adequado a cartão de link/imagem.

### Notes
- Esta versão do whatsmeow **não expõe `CanonicalURL`** no `ExtendedTextMessage` — o cartão depende de `MatchedText` + miniatura válida + título/descrição. Na prática: a **URL precisa aparecer no corpo (`text`)** da mensagem pro WhatsApp atrelar o preview; `url` sozinho (fora do texto) pode não renderizar.
- `/send/link` **não** é bloqueado em `@newsletter` (ao contrário de botão/lista/carrossel) — é justamente o formato clicável e leve recomendado para canais.

## v0.16.11

### Features
- **`POST /send/button` agora aceita imagem no cabeçalho** (`image`: URL http(s) ou data URI `data:image/...;base64,...`). Renderiza **foto + botões numa única mensagem nativa** em conversa/grupo — antes o único jeito de ter foto com botão era carrossel de 1 card. A imagem entra como `Header.Media` (mesmo caminho do card do carrossel), com miniatura JPEG embutida (`gerarThumbnail`). JPEG recomendado.
- **`id` determinístico opcional** em `ButtonStruct` e `CarouselStruct`. Se informado, vira o id da mensagem no WhatsApp (antes era sempre gerado) — permite retry idempotente e consultar depois via `/message/status`. `sendText`/`sendMedia` já tinham; botão e carrossel eram os que faltavam para o fallback seguro.

### Fixes
- **Interativos em canal agora são recusados com motivo.** `/send/button`, `/send/list` e `/send/carousel` para um JID `@newsletter` retornam 400 `"canais do WhatsApp não suportam <tipo>; use texto, mídia ou enquete"`. Antes a API aceitava, o WhatsApp gravava e o leitor via só o placeholder cinza "não é possível carregar, use o celular". Canal é broadcast puro, não renderiza mensagem interativa.

### Notes
- Carrossel Premium multi-card (com critério de preço histórico) segue como atividade futura — não faz parte desta entrega. Esta versão cobre a primitiva técnica: foto + botão numa mensagem, via `/send/button` com `image` (ou carrossel de 1 card, que continua válido).

## v0.16.10

### Improvements
- **`GET /polls/{id}/results` agora devolve o TEXTO das opções, não só o hash.** O voto do WhatsApp só carrega o SHA-256 do texto da opção, então o endpoint respondia `optionCounts: { "<hash>": 4 }` — ilegível. Agora a resposta traz `options[]` com `{ name, hash, count, percentage, known }`, `question`, `totalVoters` e `voters[].selectedOptionNames`. Ordenado por mais votada.
- **Como o texto é recuperado (híbrido):** no envio, `POST /send/poll` passa a gravar as opções (texto + hash) numa tabela nova `poll_options` (criada sozinha no boot, via auto-migração — best-effort, não impede o envio). No results, faz o join hash→texto. Para enquetes enviadas antes desta versão, o chamador pode passar as opções no query — `?options=Sim|Não` ou repetido `?option=Sim&option=Não` — que o backend calcula o mesmo SHA-256 e rotula. As opções do query também sobrepõem/completam o que estiver gravado.
- **Opções com zero voto agora aparecem** (antes sumiam), com `count: 0`. Percentual é sobre o total de votantes.
- `known: false` marca votos para uma opção que não conseguimos rotular (ex.: enquete antiga sem registro e sem `?options`) — o hash ainda vem, então nada se perde.
- O hashing foi confirmado empiricamente contra votos reais em produção: `sha256("Sim")`, `sha256("SIM")` e `sha256("NÃO")` batem com os hashes armazenados (case-sensitive, acento/emoji preservados).

### Fixes
- Removido o `fmt.Printf("[POLL DEBUG] ...")` que imprimia no stdout a cada voto recebido (ruído em produção, 5 linhas por voto).

### Notes
- `totalVotes` foi mantido (== `totalVoters`, uma linha por votante) por compatibilidade; `optionCounts` (hash→count) também continua na resposta.
- Enquete com 0 voto mas com opções conhecidas agora responde **200** (mostra as opções zeradas) em vez de 404. O 404 fica só quando não há nem voto nem opção para exibir.

## v0.16.9

### Fixes
- **Images sent to a channel showed a grey placeholder instead of the picture** — media messages went out with no `JPEGThumbnail`, so WhatsApp drew a download box rather than rendering the image. In a group it went unnoticed because the phone's auto-download fills it in; a channel (`@newsletter`) has no auto-download, so the image simply never appeared. Both `sendMediaFileWithRetry` (file/base64) and `sendMediaUrlWithRetry` (by URL) build their messages independently, and each has a newsletter and a normal variant — all 8 construction points now set the thumbnail, plus 2 in `sendStatusMedia` (status/stories had the same defect, outside the original scope).
- Thumbnail generation is centralised in a new `gerarThumbnail` helper (72px wide, aspect preserved, JPEG quality 50 — measured at 1.2–1.3 KB). The logic already existed inline inside the carousel builder; the carousel now calls the helper, removing the duplicate.
- Failures are swallowed on purpose: a broken/404/truncated image, or any video, returns `nil` and the message is sent without a thumbnail. `JPEGThumbnail` is an optional protobuf field, so that is exactly the previous behaviour — a missing thumbnail is acceptable degradation, a send that fails would be a regression.
- Added a guard the original inline code lacked: a decoded image reporting zero width would make the aspect-ratio division produce `+Inf` and the resulting `int` allocate an absurd buffer.

### Notes
- **Video still has no thumbnail** (returns `nil`): `image.Decode` cannot read an MP4 container. Generating one requires extracting a frame with ffmpeg — deliberately left out so it would not hold up the image fix.
- **WebP works.** Verified empirically that `github.com/chai2010/webp` registers its decoder with `image.Decode` (`format="webp"`), so WebP sources produce thumbnails like JPEG/PNG.
- First test file in the repo: `pkg/sendMessage/service/thumbnail_test.go` covers JPEG/PNG/WebP/1x1/panoramic plus the nil-on-garbage contract (404 HTML, MP4, empty, nil, truncated), so a future refactor cannot turn a decode failure back into a failed send.
- Pre-existing and untouched: `SendLink` passes the full downloaded image as `JPEGThumbnail` instead of a resized one, which can put megabytes in the field. Worth a separate look.

## v0.16.8

### Fixes
- **`POST /send/button` printed the title twice on the phone** — the title was written into two places of the same `InteractiveMessage`: prefixed in bold at the top of the `Body` text (`body := "*" + data.Title + "*"`) *and* set as `Header.Title`. WhatsApp renders the header and the body as separate areas, so both showed up and the message opened with the title repeated on two lines before the description. `Body` now carries only the description; the title stays in the `Header` alone.
- Also fixes a side effect of the old concatenation: with an empty title the body started with a stray `**`, and the trailing `\n` after the description added blank space above the buttons.
- Guard kept for the case where only a title is supplied and no description: the title then becomes the body and the header is dropped, because an `InteractiveMessage` with an empty `Body` is rejected by WhatsApp. `/send/button` already requires `description` at the handler, so this only matters for callers using the service directly.
- `POST /send/list` and `POST /send/carousel` were checked and are **not** affected — they map title/description to their own protobuf fields with no duplication.

## v0.16.7

### Fixes
- **Webhook no longer leaks `@lid` instead of the phone number on messages you sent** — WhatsApp is migrating addressing from phone number (`@s.whatsapp.net`) to LID (`@lid`), an opaque id. The normalization in `myEventHandler` only covered one path: `Sender` is a LID *and* `SenderAlt` carries the number. On an `IsFromMe` message (the echo of a message sent from the phone/another device) `SenderAlt` comes back **empty**, so the condition never matched, the `else` branch just stripped the device suffix, and `Info.Chat`/`Info.Sender` reached the webhook as raw `@lid` — with no phone number anywhere the consumer would look for one. Confirmed against production logs: the old swap fired 2515 times in 6h for received messages (which did work) and never for `IsFromMe`.
- Normalization now resolves the number from three sources, in order: `SenderAlt` (received messages, unchanged behaviour), `RecipientAlt` (only when `IsFromMe` — on a received message `RecipientAlt` is *our own* number, so using it there would be wrong), then the LID↔number mapping whatsmeow keeps locally (`Store.LIDs.GetPNForLID`, local store lookup, no network call to WhatsApp). `Info.Chat` now carries the phone number for both directions, so existing consumers reading `Info.Chat` work without changes.
- Group and newsletter chats are untouched: `Info.Chat` stays the group JID (`@g.us`) and only `Info.Sender` is resolved. The LID is never discarded — it always ends up in `Info.SenderAlt`. When the mapping is genuinely unknown the LID is kept rather than emitting an empty field.

### Improvements
- Replaced the hand-rolled `cleanSenderID` string surgery with whatsmeow's own `JID.ToNonAD()` for stripping the device suffix (`:12@…`), and dropped the now-unused helper.
- The LID path logs one line per message instead of two (it was ~5000 lines / 6h at INFO on a single busy instance).

### CI/CD
- **Image version no longer stamps as `main`** — the build passed `VERSION=${{ github.ref_name }}`, which on a push to the default branch is literally the string `main`, so anything running the `:latest` image reported `Starting Evolution GO version main`. The build arg now comes from the `VERSION` file, so the same number is stamped whether the image was built from a branch push or from a `v*` tag.
- Pushes to `main` now also publish the plain version tag (e.g. `0.16.7`) alongside `latest` and `sha-…`, so a specific build can be pinned without waiting for a release tag.
- The workflow writes a job summary with the published version, commit and the ready-to-use `docker pull` line.
- **New `deploy/docker-compose.selfhost.yml`** — plain Compose (no Swarm) stack for running this project in another environment straight from the published image: `evolution-go` + `postgres` + `watchtower` for auto-update. The GHCR package is public, so the pull needs no `docker login`; only `GLOBAL_API_KEY` and `DB_PASSWORD` have to be supplied via `.env`.

## v0.16.6

### Fixes
- **`POST /group/participant` works again** — `ValidateJIDFields` only handled string fields. For an array field such as `participants`, the `value.(string)` assertion failed and `strValue` got the zero value `""`, which then matched the `else if strValue == ""` branch: every request was rejected with `participants is required and cannot be empty` before the handler ran. No participant format worked (bare number, `@c.us`, `@s.whatsapp.net`) because the content was never read at all. The middleware now uses a type switch with `string` and `[]interface{}` branches plus a `default` that returns an explicit 400 for an invalid type. Array items are validated and normalized individually, matching what `ValidateMultipleNumbers` already did for `/group/create`.
- **`/group/participant` validated a field that does not exist** — the route asked for validation of `number`, but `AddParticipantStruct` uses `groupJid`. Since `number` is never present in the body, validation was a silent no-op and `groupJid` was never normalized. Changed to `ValidateJIDFields("groupJid", "participants")`.

### Known issues (not fixed here)
- The same non-existent-field pattern remains on 7 `/group` routes (`info`, `invitelink`, `photo`, `name`, `description`, `settings`, `leave` — all ask for `number` while their structs use `groupJid`) and on `/community/add` + `/community/remove` (ask for `number`/`communityId` while the struct uses `communityJid`/`groupJid`). JID validation is therefore a no-op on those 9 routes. Deliberately left alone: enabling validation where there is none today can introduce a 400 in flows that currently work, so it needs its own change plus tests.
- This CHANGELOG has no entries for v0.12.0 through v0.16.5. Note that `Makefile` derives its version from `grep -om1 "v[0-9].*" CHANGELOG.md`, so a `make`-driven build stamps the topmost entry here — keep it in sync with the `VERSION` file.

## v0.11.2

### Fixes
- Group metadata parsing now accepts WhatsApp responses that omit `creation` for legacy/community groups, avoiding misleading parse warnings while preserving the group with an unknown creation date.

## v0.11.1

### Improvements
- **Real group activity**: `GET /group/list` now exposes `lastMessageAt`, `lastMessageId` and `lastMessageStatus` from the local message index.
- **Incoming message indexing**: `Message` events are persisted by canonical JID so the latest activity can be identified per group.
- **Legacy compatibility**: activity lookup accepts rows stored without the server suffix in the JID.

### Fixes
- Group listing no longer treats name/description changes as the last message date.
- Groups without indexed activity are not automatically classified as inactive.

## v0.7.1

**Docker:** `evoapicloud/evolution-go:0.7.1`

### 🆕 New Features
- **Test-send modal in Manager** — new modal in the embedded manager UI to test message sending directly from the panel, covering text, media and interactive message types. Useful for validating an instance right after pairing without leaving the manager.

### 🔧 Improvements / CI
- **whatsmeow-lib SHA now pinned in the public sync** — the `sync-releases` workflow previously re-cloned whatsmeow `main` on every run, so the SHA listed in the CHANGELOG could drift from what the public repos actually built against. The workflow now captures the SHA from the dev submodule and checks out that exact commit in the target, restoring release reproducibility.
- **Repository cleanup** — dropped tracked binaries (`evolution-go`, `build/server`), IDE config (`.idea/`) and scratch files (`DIFF-COMPLETO.txt`, `API-INTERACTIVE-DOCS.txt`, `carousel-sender.html`). Expanded `.gitignore` to prevent reincidence.

### 📝 Docs
- **Postman collection** — added `Set Proxy` request and multipart hints on `/send/media`; collection file renamed from `Evolution GO.postman_collection (2).json` to `Evolution GO.postman_collection.json`.
- **Interactive messages docs** — additional examples and corrections.

## v0.7.0

**Docker:** `evoapicloud/evolution-go:0.7.0`

### 🆕 New Features
- **Multi-platform interactive messages** — Buttons, lists and carousel working on Android, iOS and WhatsApp Web/Desktop
  - **SendButton**: removed `ViewOnceMessage` wrapper that blocked rendering on iOS and WhatsApp Web; `Footer` and `Header` are now conditional
  - **SendList**: migrated from `InteractiveMessage`/`NativeFlowMessage` to legacy `ListMessage` (native protobuf) for broad compatibility
  - **SendCarousel**: new endpoint `POST /send/carousel` with cards (image, text, footer, buttons) and automatic JPEG thumbnail generation for instant image loading
  - `whatsmeow-lib`: added `biz` node for `InteractiveMessage` and pinned `product_list` type on the `biz` node for `ListMessage`
- **Base64 media support on `/send/media`** — The `url` field on `POST /send/media` now also accepts base64-encoded media. When the value does not start with `http://` or `https://`, it is treated as base64 and decoded; reuses the existing `SendMediaFile` flow
- **WhatsApp status endpoints** — new `POST /send/status/text` and `POST /send/status/media` publish text/image/video status to `status@broadcast`. Media endpoint supports both JSON (with URL) and multipart/form-data (file upload). Thanks @Eduardo-gato (#15)
- **Webhook routing for GROUP / NEWSLETTER** — when the primary `MESSAGE` / `SEND_MESSAGE` / `READ_RECEIPT` subscription is absent, events from `@g.us` chats are forwarded to `GROUP` subscribers and events from `@newsletter` chats to `NEWSLETTER` subscribers. Thanks @oismaelash (#18)

### 🔧 Improvements
- **Proxy protocol** — new optional `protocol` field (and `PROXY_PROTOCOL` env) supporting `http`, `https`, `socks5`. Replaces the hardcoded SOCKS5 dialer with `client.SetProxyAddress`, fixing HTTP-proxy QR pairing (#12). Thanks @TBDevMaster (#13)
- **WhatsApp Web version cache** — `fetchWhatsAppWebVersion` now caches the result for 1 hour with a mutex instead of issuing one request per instance startup. Thanks @VitorS0uza (#24)
- **Manager flicker fix** — instance page no longer replaces the list with skeleton cards on every 5s polling cycle (`hasLoaded` flag). Thanks @TBDevMaster (#14), closes #11
- **`WEBHOOKFILES` → `WEBHOOK_FILES`** — `.env.example`, docker-compose and docs aligned with the env var the runtime actually reads. Thanks @VitorS0uza (#22)
- **Dependency cleanup** — removed unused `github.com/EvolutionAPI/evo-gate` from `go.mod`
- **whatsmeow-lib** bumped to `0923702fb`
- **Telemetry removed** — dropped legacy `pkg/telemetry`

### 🐛 Bug Fixes
- **`/message/edit`** — was silently ignored because the edit payload used `Conversation` while the original message was sent as `ExtendedTextMessage`. WhatsApp requires matching types; now the edit uses `ExtendedTextMessage` and the response returns the actual server timestamp instead of the zero value. Closes #16
- **Sticker upload to S3/MinIO** — when `webp.Decode` or `png.Encode` failed, the whole media pipeline aborted and the sticker was lost from the webhook. Now we log a warning and keep the raw `.webp` bytes so the sticker still reaches the bucket. Closes #5
- **Multipart `/send/media`** — the binary-upload branch silently dropped `mentionAll`, `mentionedJid` and `quoted`. These fields now parse from the form (with `mentionedJid` accepting repeated or comma-separated values) and reach the send service. Closes #2

### ⚠️ Breaking changes
- **Proxy** — previously all proxies were forced through SOCKS5. If you run SOCKS5 on a non-standard port (anything outside 1080/2080/42000-43000), set `PROXY_PROTOCOL=socks5` in the env or pass `"protocol": "socks5"` in the proxy body explicitly — otherwise the new protocol inference will fall back to HTTP.

### 📝 Docs
- **README** — updated WhatsApp support number and issue templates
- **Interactive messages guide** — new `docs/wiki/guias-api/api-interactive.md`
- **Proxy docs** — environment variables, configuration guide and API reference updated with the new `protocol` field

## v0.6.1

### 🆕 New Features
- **Group invite info endpoint** — `GET /group/invite-info` to get group details from invite link
- **Enhanced media sending** — GIF playback, video stickers, and transparent sticker support

### 🐛 Bug Fixes
- **Admin revoke** — Allow deleting messages from others in groups (admin revoke)

### 🔧 Improvements
- **Version management** — Reads version from `VERSION` file with ldflags fallback
- **CORS global middleware** — Applied before all routes
- **Makefile compatibility** — Fixed `$(shell)` syntax for GNU Make 3.81 (macOS default)
- **CI/CD cleanup** — Removed `develop` branch trigger and `homolog` tag from Docker workflow
- **README updated** — New links, documentation, and hosting info

## v0.6.0

### 🆕 New Features
- **Version from VERSION file** — Reads version from `VERSION` file at startup instead of hardcoded value

### 🔧 Improvements
- **Makefile compatibility** — Fixed `$(shell)` syntax for GNU Make 3.81 (macOS default)

## v0.5.4

### 🔧 Improvements
- **Update whatsmeow lib**

## v0.5.3

**Docker:** `evoapicloud/evolution-go:0.5.3`

### 🔧 Improvements

- **Update context handling in service methods** 
  - Refactored multiple service methods across various packages to include `context.Background()` as the first argument in client calls. This change ensures that all client interactions are properly context-aware, allowing for better cancellation and timeout management.
  - Updated methods in `call_service.go`, `community_service.go`, `group_service.go`, `message_service.go`, `newsletter_service.go`, `send_service.go`, `user_service.go`, and `whatsmeow.go` to enhance consistency and reliability in handling requests.
  - This adjustment improves the overall robustness of the API by ensuring that all client calls can leverage context for better control over execution flow and resource management.

## v0.5.2

**Docker:** `evoapicloud/evolution-go:0.5.2`

### 🆕 New Features
- **SetProxy Endpoint**: New endpoint `POST /instance/proxy/{instanceId}` to configure proxy for instances
  - Support for proxy with/without authentication
  - Validation of required fields (host, port)
  - Automatic cache update via reconnection
  - Integrated Swagger documentation

### 🔧 Improvements
- **CheckUser Fallback Logic**: Implemented intelligent fallback logic
  - If `formatJid=true` returns `IsInWhatsapp=false`, automatically retries with `formatJid=false`
  - Significant improvement in valid user detection
  - Added `RemoteJID` field to use WhatsApp-validated JID
- **LID/WhatsApp JID Swap**: Automatic handling of special cases
  - When `Sender` comes as `@lid` and `SenderAlt` comes as `@s.whatsapp.net`
  - Automatic inversion: `Sender` and `Chat` receive `@s.whatsapp.net`, `SenderAlt` receives `@lid`
  - Detailed logs for tracking swaps

### 🐛 Bug Fixes
- **SendMessage**: Standardization of WhatsApp-validated `remoteJID` usage
- **User Validation**: Improvement in phone number validation and formatting

---

## v0.5.1

**Docker:** `evoapicloud/evolution-go:0.5.1`

### 🔧 Improvements
- **Instance Deletion**: Enhance instance deletion and media storage path resolution
- **Media Storage**: Improvements in media storage and path resolution

---

## v0.5.0

**Docker:** `evoapicloud/evolution-go:0.5.0`

### 🔧 Improvements
- **Media Storage**: Enhance media storage and logging in Whatsmeow event handling
- **Retry Logic**: Implement retry logic for client connection and message sending
- **Media Handling**: Enhance media handling in event processing

---

## v0.4.9

**Docker:** `evoapicloud/evolution-go:0.4.9`

### 🔧 Improvements
- **Connection Handling**: Add instance update test scenarios and improve connection handling
- **FormatJid Field**: Update FormatJid field to pointer type for better handling in message structures
- **Dependencies**: Update dependencies and fix presence handling in Whatsmeow integration

---

## v0.4.8

**Docker:** `evoapicloud/evolution-go:0.4.8`

### 🔧 Improvements
- **Audio Duration**: Improve audio duration parsing in convertAudioToOpusWithDuration function

---

## v0.4.7

**Docker:** `evoapicloud/evolution-go:0.4.7`

### 🔧 Improvements
- **Phone Number Formatting**: Improve phone number formatting and validation in user service
- **Brazilian/Portuguese Numbers**: Update Brazilian and Portuguese number formatting in utils

### 🆕 New Features
- **Media Handling**: Enhance media handling in event processing

---

## v0.4.6

**Docker:** `evoapicloud/evolution-go:0.4.6`

### 🆕 New Features
- **User Existence Check**: Add user existence check configuration and JID validation middleware

---

## v0.4.5

**Docker:** `evoapicloud/evolution-go:0.4.5`

### 🔧 Improvements
- **Dependencies**: Update dependencies and enhance audio conversion functionality

---

## v0.4.4

**Docker:** `evoapicloud/evolution-go:0.4.4`

### 🆕 New Features
- **CLAUDE.md**: Add CLAUDE.md for project documentation and enhance RabbitMQ connection handling

---

## v0.4.3

**Docker:** `evoapicloud/evolution-go:0.4.3`

### 🔧 Improvements
- **PostgreSQL Connection**: Fix in PostgreSQL connection configuration for session auth
  - Controlled configuration of pool, idle, etc.
  - Adjustment on top of whatsmeow lib
- **User Endpoints**: Fix in 'User Info' and 'Check User' endpoints
  - Now return with contact's LID information

---

## v0.3.0

### 🆕 New Features
- **Own Message Reactions**: Additional 'fromMe' parameter using Chat id
- **CreatedAt Field**: CreatedAt field added to instances table

---

## v0.2.0

### 🆕 New Features
- **Advanced Settings**: Advanced configurations in instance creation
  - `alwaysOnline` (still to be implemented)
  - `rejectCall` - Automatically reject calls
  - `msgRejectCall` - Call rejection message
  - `readMessages` - Automatically mark messages as read
  - `ignoreGroups` - Ignore group messages
  - `ignoreStatus` - Ignore status messages
- **Advanced Settings Routes**: New routes for get and update of advanced settings
- **QR Code Control**: `QRCODE_MAX_COUNT` variable to control how many QR codes to generate before timeout
- **AMQP Events**: `AMQP_SPECIFIC_EVENTS` variable to individually select which events to receive in RabbitMQ

### 🔧 Improvements
- **Reconnect Endpoint**: Fix in reconnect endpoint
- **Sender Info**: `Sender` and `SenderAlt` no longer come with session id, only the id

### 🐛 Bug Fixes
- **QR Code Generation**: Fix to not generate QR code automatically after disconnection or logout

---

## v0.1.0

### 🆕 Initial Features
- Base implementation of Evolution API in Go
- WhatsApp integration via whatsmeow
- Instance system
- Basic message sending endpoints
- Webhook support
- RabbitMQ and NATS integration
- Authentication system
- Swagger documentation

---

## 📋 Migration Notes

### v0.5.2
- The new `SetProxy` endpoint requires admin permissions (`AuthAdmin`)
- The `CheckUser` fallback logic is automatic and transparent
- LID/WhatsApp JID handling is automatic

### v0.4.3
- Check PostgreSQL connection settings if using postgres auth

### v0.2.0
- Review advanced settings configurations if necessary
- Configure `QRCODE_MAX_COUNT` if you want to limit QR codes
- Configure `AMQP_SPECIFIC_EVENTS` for specific RabbitMQ events

---

## 🔗 Useful Links

- **Docker Hub**: `evoapicloud/evolution-go`
- **Documentation**: Swagger available at `/swagger/`
- **GitHub**: [Evolution API Go](https://github.com/EvolutionAPI/evolution-go)

---

## 🤝 Contributing

To contribute to the project:
1. Fork the repository
2. Create a branch for your feature
3. Commit your changes
4. Open a Pull Request

---

*Last updated: October 2025*

