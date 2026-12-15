import { lazy, Suspense, type ComponentType } from "react";
import { BrowserRouter, Navigate, Route, Routes, useParams } from "react-router-dom";
import {
  Activity, BarChart3, Filter, Gift, Landmark, TicketPercent, Bell, Boxes, ClipboardList, CreditCard, FileClock, Home as HomeIcon, Map, Nfc, PawPrint, Phone, Receipt, Settings, ShoppingBag, Store, User, Users, Wallet,
} from "lucide-react";
import { AuthProvider } from "./lib/auth";
import { ConfirmProvider, LoadingState, ToastProvider } from "./ds";
import { PanelLayout, RequireRole, myNotifications, type NavGroup, type NavItem } from "./components/Layout";
import PetPublic from "./pages/public/PetPublic";
import { RequireSubscription } from "./components/Paywall";

// Code-splitting: a página pública da tag (acessada por celulares em redes lentas) não baixa os painéis.
const page = <T extends Record<string, ComponentType>>(load: () => Promise<T>, name: keyof T) =>
  lazy(() => load().then((m) => ({ default: m[name] as ComponentType })));

const Home = lazy(() => import("./pages/public/Home"));
const auth = () => import("./pages/public/Auth");
const Login = page(auth, "Login"), Register = page(auth, "Register"), ForgotPassword = page(auth, "ForgotPassword"), ResetPassword = page(auth, "ResetPassword"), VerifyEmail = page(auth, "VerifyEmail"), StopReminders = page(auth, "StopReminders");
const legal = () => import("./pages/public/Legal");
const Privacy = page(legal, "Privacy"), Terms = page(legal, "Terms");
const pets = () => import("./pages/app/Pets");
const Overview = page(pets, "Overview"), PetsPage = page(pets, "PetsPage"), PetNew = page(pets, "PetNew"), PetDetail = page(pets, "PetDetail");
const tracking = () => import("./pages/app/Tracking");
const TagsPage = page(tracking, "TagsPage"), ActivatePage = page(tracking, "ActivatePage"), ScansPage = page(tracking, "ScansPage"), MapPage = page(tracking, "MapPage");
const account = () => import("./pages/app/Account");
const ReferralPage = page(account, "ReferralPage");
const SubscriptionPage = page(account, "SubscriptionPage"), ContactsPage = page(account, "ContactsPage"), NotificationsPage = page(account, "NotificationsPage"), ProfilePage = page(account, "ProfilePage");
const partner = () => import("./pages/partner/Partner");
const PartnerDashboard = page(partner, "PartnerDashboard"), PartnerCustomers = page(partner, "PartnerCustomers"), PartnerCustomerDetail = page(partner, "PartnerCustomerDetail"),
  PartnerTags = page(partner, "PartnerTags"), PartnerSales = page(partner, "PartnerSales"), PartnerTeam = page(partner, "PartnerTeam");
const AdminDashboard = lazy(() => import("./pages/admin/Dashboard"));
const core = () => import("./pages/admin/AdminCore");
const AdminUsers = page(core, "AdminUsers"), AdminPets = page(core, "AdminPets"), AdminTags = page(core, "AdminTags"), AdminScans = page(core, "AdminScans");
const biz = () => import("./pages/admin/AdminBusiness");
const AdminSubscriptions = page(biz, "AdminSubscriptions"), AdminPlans = page(biz, "AdminPlans"), AdminFinance = page(biz, "AdminFinance"), AdminPartners = page(biz, "AdminPartners"),
  AdminCommissions = page(biz, "AdminCommissions"), AdminNotifications = page(biz, "AdminNotifications"), AdminAudit = page(biz, "AdminAudit"), AdminSettings = page(biz, "AdminSettings");
const growth = () => import("./pages/admin/AdminGrowth");
const AdminPayouts = page(growth, "AdminPayouts"), AdminFunnel = page(growth, "AdminFunnel"), AdminCoupons = page(growth, "AdminCoupons");
const partnerGrowth = () => import("./pages/partner/PartnerGrowth");
const PartnerPayouts = page(partnerGrowth, "PartnerPayouts");
const sales = () => import("./pages/admin/AdminSales");
const AdminSales = page(sales, "AdminSales"), AdminSaleDetail = page(sales, "AdminSaleDetail");
const loadAdminAlerts = () => import("./pages/admin/Dashboard").then((m) => m.loadAdminAlerts());

const tutorNav: NavGroup[] = [
  { items: [{ to: "/app", label: "Início", icon: HomeIcon, end: true }] },
  { title: "Meus animais", items: [
    { to: "/app/animais", label: "Animais", icon: PawPrint },
    { to: "/app/tags", label: "Identificações", icon: Nfc },
    { to: "/app/leituras", label: "Leituras", icon: Activity, paid: true },
    { to: "/app/mapa", label: "Localizações", icon: Map, paid: true },
  ] },
  { title: "Conta", items: [
    { to: "/app/assinatura", label: "Assinatura", icon: CreditCard },
    { to: "/app/notificacoes", label: "Notificações", icon: Bell },
    { to: "/app/contatos", label: "Contatos de emergência", icon: Phone, paid: true },
    { to: "/app/indique", label: "Indique e ganhe", icon: Gift },
    { to: "/app/perfil", label: "Perfil e segurança", icon: User },
  ] },
];
const tutorBottom: NavItem[] = [
  { to: "/app", label: "Início", icon: HomeIcon, end: true },
  { to: "/app/animais", label: "Animais", icon: PawPrint },
  { to: "/app/tags", label: "Tags", icon: Nfc },
  { to: "/app/mapa", label: "Mapa", icon: Map, paid: true },
  { to: "/app/assinatura", label: "Plano", icon: CreditCard },
];

const partnerNav: NavGroup[] = [
  { items: [{ to: "/parceiro", label: "Resultados", icon: BarChart3, end: true }] },
  { title: "Operação", items: [
    { to: "/parceiro/clientes", label: "Clientes e ativações", icon: Users },
    { to: "/parceiro/tags", label: "Estoque de tags", icon: Boxes },
  ] },
  { title: "Comercial", items: [
    { to: "/parceiro/vendas", label: "Vendas e comissões", icon: Wallet, perm: "partner.sales" },
    { to: "/parceiro/repasses", label: "Repasses", icon: Landmark, perm: "partner.sales" },
    { to: "/parceiro/equipe", label: "Equipe", icon: Users, perm: "partner.users" },
  ] },
];

const adminNav: NavGroup[] = [
  { items: [{ to: "/admin", label: "Visão geral", icon: BarChart3, end: true }, { to: "/admin/funil", label: "Funil e churn", icon: Filter, perm: "admin.dashboard" }] },
  { title: "Operação", items: [
    { to: "/admin/vendas", label: "Venda direta", icon: ShoppingBag, perm: "admin.users" },
    { to: "/admin/usuarios", label: "Usuários", icon: Users, perm: "admin.users" },
    { to: "/admin/animais", label: "Animais", icon: PawPrint, perm: "admin.pets" },
    { to: "/admin/tags", label: "Tags e estoque", icon: Boxes, perm: "admin.tags" },
    { to: "/admin/leituras", label: "Leituras e mapa", icon: Map, perm: "admin.scans" },
  ] },
  { title: "Receita", items: [
    { to: "/admin/assinaturas", label: "Assinaturas", icon: CreditCard, perm: "admin.subscriptions" },
    { to: "/admin/planos", label: "Planos", icon: ClipboardList, perm: "admin.plans" },
    { to: "/admin/cupons", label: "Cupons e indicações", icon: TicketPercent, perm: "admin.plans" },
    { to: "/admin/financeiro", label: "Financeiro", icon: Receipt, perm: "admin.finance" },
  ] },
  { title: "Rede de parceiros", items: [
    { to: "/admin/parceiros", label: "Parceiros", icon: Store, perm: "admin.partners" },
    { to: "/admin/comissoes", label: "Comissões", icon: Wallet, perm: "admin.partners" },
    { to: "/admin/repasses", label: "Repasses", icon: Landmark, perm: "admin.partners" },
  ] },
  { title: "Sistema", items: [
    { to: "/admin/notificacoes", label: "Notificações", icon: Bell, perm: "admin.audit" },
    { to: "/admin/auditoria", label: "Auditoria", icon: FileClock, perm: "admin.audit" },
    { to: "/admin/configuracoes", label: "Configurações", icon: Settings, perm: "admin.dashboard" },
  ] },
];

const isTagCode = (q: string) => /^[0-9a-z]{5}-?[0-9a-z]{5}$/i.test(q);

/** Link de ativação vindo da própria tag: /ativar/abcde-fghjk */
function ActivateRedirect() {
  const { code = "" } = useParams();
  return <Navigate to={`/app/ativar?code=${encodeURIComponent(code)}`} replace />;
}

const Fallback = () => <div className="mx-auto max-w-6xl p-6"><LoadingState variant="page" /></div>;

export default function App() {
  return (
    <AuthProvider>
      <ToastProvider>
        <ConfirmProvider>
          <BrowserRouter>
            <Suspense fallback={<Fallback />}>
              <Routes>
                <Route path="/" element={<Home />} />
                <Route path="/p/:code" element={<PetPublic />} />
                <Route path="/ativar/:code" element={<ActivateRedirect />} />
                <Route path="/entrar" element={<Login />} />
                <Route path="/cadastro" element={<Register />} />
                <Route path="/esqueci-senha" element={<ForgotPassword />} />
                <Route path="/redefinir-senha" element={<ResetPassword />} />
                <Route path="/verificar-email" element={<VerifyEmail />} />
                <Route path="/lembretes/parar" element={<StopReminders />} />
                <Route path="/privacidade" element={<Privacy />} />
                <Route path="/termos" element={<Terms />} />

                <Route element={<RequireRole roles={["CUSTOMER"]} />}>
                  <Route path="/app" element={<PanelLayout area="Minha conta" home="/app" groups={tutorNav} bottomNav={tutorBottom} loadAlerts={myNotifications} profilePath="/app/perfil" width="narrow" />}>
                    <Route index element={<Overview />} />
                    <Route path="animais" element={<PetsPage />} />
                    <Route path="animais/novo" element={<PetNew />} />
                    <Route path="animais/:id" element={<PetDetail />} />
                    <Route path="tags" element={<TagsPage />} />
                    <Route path="ativar" element={<ActivatePage />} />
                    <Route path="leituras" element={<RequireSubscription title="Leituras"><ScansPage /></RequireSubscription>} />
                    <Route path="mapa" element={<RequireSubscription title="Localizações"><MapPage /></RequireSubscription>} />
                    <Route path="notificacoes" element={<NotificationsPage />} />
                    <Route path="assinatura" element={<SubscriptionPage />} />
                    <Route path="contatos" element={<RequireSubscription title="Contatos de emergência"><ContactsPage /></RequireSubscription>} />
                    <Route path="indique" element={<ReferralPage />} />
                    <Route path="perfil" element={<ProfilePage />} />
                    <Route path="seguranca" element={<Navigate to="/app/perfil" replace />} />
                  </Route>
                </Route>

                <Route element={<RequireRole roles={["PARTNER_ADMIN", "PARTNER_OPERATOR"]} />}>
                  <Route path="/parceiro" element={<PanelLayout area="Parceiro" home="/parceiro" groups={partnerNav} loadAlerts={myNotifications} profilePath="/parceiro/perfil"
                    search={{ placeholder: "Buscar cliente…", go: (q) => `/parceiro/clientes?q=${encodeURIComponent(q)}` }} />}>
                    <Route index element={<PartnerDashboard />} />
                    <Route path="clientes" element={<PartnerCustomers />} />
                    <Route path="clientes/:id" element={<PartnerCustomerDetail />} />
                    <Route path="tags" element={<PartnerTags />} />
                    <Route path="vendas" element={<PartnerSales />} />
                    <Route path="equipe" element={<PartnerTeam />} />
                    <Route path="repasses" element={<PartnerPayouts />} />
                    <Route path="perfil" element={<ProfilePage />} />
                  </Route>
                </Route>

                <Route element={<RequireRole roles={["SUPER_ADMIN", "ADMIN"]} />}>
                  <Route path="/admin" element={<PanelLayout area="Administração" home="/admin" groups={adminNav} loadAlerts={loadAdminAlerts} profilePath="/admin/perfil"
                    search={{ placeholder: "Buscar usuário ou código de tag", go: (q) => isTagCode(q) ? `/admin/tags?q=${encodeURIComponent(q)}` : `/admin/usuarios?q=${encodeURIComponent(q)}` }} />}>
                    <Route index element={<AdminDashboard />} />
                    <Route path="vendas" element={<AdminSales />} />
                    <Route path="vendas/:id" element={<AdminSaleDetail />} />
                    <Route path="usuarios" element={<AdminUsers />} />
                    <Route path="animais" element={<AdminPets />} />
                    <Route path="tags" element={<AdminTags />} />
                    <Route path="leituras" element={<AdminScans />} />
                    <Route path="assinaturas" element={<AdminSubscriptions />} />
                    <Route path="planos" element={<AdminPlans />} />
                    <Route path="financeiro" element={<AdminFinance />} />
                    <Route path="parceiros" element={<AdminPartners />} />
                    <Route path="comissoes" element={<AdminCommissions />} />
                    <Route path="repasses" element={<AdminPayouts />} />
                    <Route path="funil" element={<AdminFunnel />} />
                    <Route path="cupons" element={<AdminCoupons />} />
                    <Route path="notificacoes" element={<AdminNotifications />} />
                    <Route path="auditoria" element={<AdminAudit />} />
                    <Route path="configuracoes" element={<AdminSettings />} />
                    <Route path="perfil" element={<ProfilePage />} />
                  </Route>
                </Route>

                <Route path="*" element={<Navigate to="/" replace />} />
              </Routes>
            </Suspense>
          </BrowserRouter>
        </ConfirmProvider>
      </ToastProvider>
    </AuthProvider>
  );
}
