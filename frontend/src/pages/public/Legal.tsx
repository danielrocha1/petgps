import { Link } from "react-router-dom";
import { Logo } from "../../ds";

// Documentos INICIAIS. Trechos marcados com [REVISÃO JURÍDICA] precisam ser validados por advogado antes da produção.
function Doc({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="min-h-dvh bg-bg">
      <header className="border-b border-line bg-surface"><div className="mx-auto flex max-w-3xl items-center px-5 py-4"><Link to="/"><Logo /></Link></div></header>
      <article className="mx-auto max-w-3xl space-y-4 px-5 py-12 text-[15px] leading-relaxed text-fg-2 [&_b]:text-fg [&_h2]:mt-10 [&_h2]:type-h3 [&_h2]:text-fg [&_li]:ml-5 [&_li]:list-disc [&_li]:pl-1">
        <h1 className="type-h1 text-fg">{title}</h1>
        <p className="rounded-xl border border-warning/25 bg-warning-soft px-4 py-3 text-[13.5px] text-fg">Versão inicial de 01/12/2026. Os pontos marcados com [REVISÃO JURÍDICA] serão revisados antes do lançamento comercial.</p>
        {children}
      </article>
    </div>
  );
}

export function Privacy() {
  return (
    <Doc title="Política de Privacidade">
      <h2>1. Quem somos</h2>
      <p>A PETGPS oferece identificação de animais por tags NFC e QR Code. Controlador dos dados: [REVISÃO JURÍDICA: razão social, CNPJ, endereço e contato do Encarregado (DPO)].</p>
      <h2>2. Dados que tratamos</h2>
      <ul>
        <li>Tutores: nome, e-mail, telefone, dados dos animais e contatos de emergência informados por você.</li>
        <li>Quem lê uma tag: data e hora da leitura, origem (NFC/QR), identificador do navegador e um código derivado do IP (pseudonimizado). <b>Localização somente se você autorizar</b>, com latitude, longitude e precisão informadas pelo navegador, ou um ponto que você marcar no mapa.</li>
        <li>Pagamentos: processados pelo Mercado Pago. Não armazenamos dados de cartão.</li>
      </ul>
      <h2>3. Para que usamos</h2>
      <ul>
        <li>Avisar o responsável pelo animal sobre leituras e localizações (execução do contrato e consentimento de quem compartilha a localização).</li>
        <li>Prevenir fraudes, spam e leituras automatizadas (legítimo interesse).</li>
        <li>Cobrança das assinaturas e obrigações fiscais (cumprimento de obrigação legal).</li>
      </ul>
      <p>[REVISÃO JURÍDICA: confirmar as bases legais da LGPD art. 7º para cada finalidade.]</p>
      <h2>4. Compartilhamento</h2>
      <p>A localização é enviada <b>somente ao responsável pelo animal</b> e nunca é exibida publicamente. Clínicas parceiras veem apenas dados cadastrais dos clientes que atenderam — nunca localizações. Operadores: provedor de e-mail transacional, Mercado Pago, provedor de nuvem e, se você optar, WhatsApp Business (Meta). [REVISÃO JURÍDICA: listar operadores e transferência internacional.]</p>
      <h2>5. Retenção</h2>
      <p>Localizações: até 365 dias. Código derivado do IP: até 90 dias. Registros de pagamento: pelo prazo legal. Ao excluir a conta, apagamos localizações, contatos e dados dos animais; pagamentos são mantidos anonimizados pelo prazo fiscal. [REVISÃO JURÍDICA: validar prazos.]</p>
      <h2>6. Seus direitos</h2>
      <p>No painel (Perfil &gt; Privacidade) você pode exportar todos os seus dados e excluir sua conta. Para outras solicitações: [REVISÃO JURÍDICA: e-mail do DPO].</p>
      <h2>7. Segurança</h2>
      <p>Senhas com hash Argon2id, conexões HTTPS, controle de acesso por função, isolamento entre parceiros e trilha de auditoria.</p>
    </Doc>
  );
}

export function Terms() {
  return (
    <Doc title="Termos de Uso">
      <h2>1. O serviço</h2>
      <p>A PETGPS é um serviço de identificação colaborativa. <b>Não é um rastreador GPS em tempo real</b>: a localização só existe quando alguém lê a tag e autoriza o compartilhamento. Não garantimos que o animal será encontrado.</p>
      <h2>2. Conta e tags</h2>
      <p>Você é responsável pela veracidade dos dados e pela guarda do PIN de ativação. Bloqueie imediatamente uma tag extraviada pelo painel.</p>
      <h2>3. Planos, adesão e cobrança</h2>
      <ul>
        <li>A adesão é paga uma única vez, diretamente na entrega da tag, e cobre a tag física e a ativação.</li>
        <li>As assinaturas são recorrentes, cobradas pelo Mercado Pago na periodicidade do plano escolhido.</li>
        <li>Planos com compromisso (ex.: anual) têm cobrança mensal durante o período contratado. [REVISÃO JURÍDICA: regras de cancelamento antecipado, multa, direito de arrependimento (CDC art. 49) e reajuste.]</li>
        <li>Parcelamento não é oferecido no momento.</li>
      </ul>
      <h2>4. Uso aceitável</h2>
      <p>É proibido usar a plataforma para rastrear pessoas, coletar dados de terceiros ou automatizar leituras.</p>
      <h2>5. Responsabilidade</h2>
      <p>[REVISÃO JURÍDICA: limitação de responsabilidade, foro, legislação aplicável, canais de atendimento.]</p>
    </Doc>
  );
}
