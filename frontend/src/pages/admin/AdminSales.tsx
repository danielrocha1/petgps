import { SaleCustomerDetail, SaleCustomerList } from "../../components/SaleFlow";
import { Alert } from "../../ds";

export function AdminSales() {
  return (
    <SaleCustomerList channel="admin" title="Venda direta"
      description="Clientes atendidos pela equipe PETGPS, com tags do estoque central."
      extra={<Alert tone="info" className="mb-5" title="Como funciona uma venda">Cadastre o tutor, depois o animal, e ative a tag que você vai entregar. O tutor recebe um e-mail para definir a senha e, no painel dele, escolhe o plano e paga pelo Mercado Pago.</Alert>} />
  );
}

export function AdminSaleDetail() {
  return <SaleCustomerDetail channel="admin" />;
}
