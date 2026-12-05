import { useEffect, useState, type ReactNode, type FormEvent } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ErrorBoundary } from '@/components/error-boundary';
import { Toaster } from '@/components/ui/toaster';
import { TooltipProvider } from '@/components/ui/tooltip';
import NotFound from '@/pages/not-found';
import { Link, Route, Switch, useLocation, Router as WouterRouter } from 'wouter';
import { Activity, ArrowRight, CircleHelp, Clock3, CreditCard, Gauge, Laptop, ListFilter, LockKeyhole, Monitor, Router as RouterIcon, Search, ShieldCheck, Smartphone, Users, Wifi, Wrench } from 'lucide-react';
import ernestonetMark from '../mikrotik/hotspot/assets/ernestonet-mark.svg';

const queryClient = new QueryClient();
const adminSections = ['Visão geral', 'Clientes', 'Planos', 'Pagamentos', 'Assinaturas', 'Dispositivos', 'Usuários online', 'MikroTik', 'Logs', 'Configurações'];

function Brand() {
  return <Link href="/" className="brand" data-testid="link-brand"><span className="brand-mark"><img src={ernestonetMark} alt="" /></span><span>ernesto<span style={{color:'hsl(var(--primary))'}}>net</span></span></Link>;
}

function Shell({ children }: { children: ReactNode }) {
  const [location] = useLocation();
  const [adminAuthenticated, setAdminAuthenticated] = useState(false);
  useEffect(() => {
    fetch('/api/auth/me', { credentials: 'include' })
      .then(async (response) => response.ok ? response.json() : null)
      .then((data) => setAdminAuthenticated(Boolean(data?.user?.role)))
      .catch(() => setAdminAuthenticated(false));
  }, []);
  const adminArea = location === '/admin' || location === '/instalacao';
  return <div className="app-shell">
    <header className="topbar">
      <Brand />
      <nav className="nav-links" aria-label="Navegação principal">
        {adminArea ? <>
          {adminAuthenticated && <Link href="/admin" className={`nav-link ${location === '/admin' ? 'active' : ''}`} data-testid="link-operacao">Painel</Link>}
          {adminAuthenticated && <Link href="/instalacao" className={`nav-link ${location === '/instalacao' ? 'active' : ''}`} data-testid="link-instalacao">Instalação</Link>}
        </> : <>
          <Link href="/" className={`nav-link ${location === '/' ? 'active' : ''}`} data-testid="link-portal">Portal</Link>
          <Link href="/cliente" className={`nav-link ${location === '/cliente' ? 'active' : ''}`} data-testid="link-cliente">Minha conta</Link>
          <Link href="/admin/login" className={`nav-link ${location === '/admin/login' || location === '/admin' ? 'active' : ''}`} data-testid="link-administrador">Administrador</Link>
        </>}
      </nav>
      {adminArea && adminAuthenticated && <div className="local-pill" data-testid="status-local-only"><span className="local-dot"/><span>Área administrativa</span></div>}
    </header>
    {children}
    <footer className="page footer-note"><span>ErnestoNet · internet de bairro, sem complicação.</span><span>Sistema executado no MikroTik ou neste ambiente de desenvolvimento.</span></footer>
  </div>;
}

function AppPage() {
  const [, navigate] = useLocation();
  const [mode, setMode] = useState<'entrar'|'cadastro'>('entrar');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [plans, setPlans] = useState<Array<{id:string;name:string;priceCents:number;durationDays:number;maxDevices:number}>>([]);
  useEffect(() => {
    fetch('/api/plans')
      .then(async (response) => response.ok ? response.json() : null)
      .then((data) => setPlans(data?.plans ?? []))
      .catch(() => setPlans([]));
  }, []);
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setMessage('');
    const form = new FormData(e.currentTarget);
    const username = String(form.get('username') ?? '');
    const password = String(form.get('password') ?? '');
    try {
      const response = await fetch(mode === 'cadastro' ? '/api/auth/register' : '/api/customer/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify(mode === 'cadastro'
          ? { name: String(form.get('name') ?? ''), email: String(form.get('email') ?? ''), username, password, planId: plans[0]?.id }
          : { username, password }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || 'Não foi possível entrar.');
      setMessage(mode === 'cadastro' ? 'Cadastro criado.' : 'Acesso confirmado.');
      navigate('/cliente');
    } catch (error) {
      setMessage(error instanceof Error ? error.message : 'Falha ao entrar.');
    } finally {
      setBusy(false);
    }
  }
  return <Shell><main className="page">
    <section className="portal-hero">
      <div>
        <div className="eyebrow">Internet perto de casa · MikroTik HotSpot</div>
        <h1>Conexão simples.<br/><span>Do seu jeito.</span></h1>
        <p className="lede">Internet pré-paga para sua rotina. Veja seu plano, saiba por quanto tempo está válido e conecte seus aparelhos com clareza.</p>
        <div style={{display:'flex',gap:11,flexWrap:'wrap',marginTop:25}}>
          <a className="btn" href="#plano" data-testid="button-ver-plano">Conhecer o plano <ArrowRight size={15}/></a>
          <Link className="btn btn-outline" href="/cliente" data-testid="button-conta-exemplo">Ver conta de exemplo</Link>
        </div>
        <div className="hero-note"><ShieldCheck size={15}/> Sem letras miúdas. Confira validade e dispositivos antes de conectar.</div>
      </div>
      <div className="hero-art" aria-label="Ilustração de sinal de internet chegando à vizinhança" data-testid="visual-sinal">
        <div className="art-kicker">Conexão que acompanha você</div>
        <div className="art-title">Um sinal.<br/>Várias boas<br/>conexões.</div>
        <div className="signal-path"/><i className="signal-node node-one"/><i className="signal-node node-two"/><i className="signal-node node-three"/>
        <div className="art-foot"><span>REDE DE BAIRRO</span><span>ERNESTONET / 01</span></div>
      </div>
    </section>
    <section className="portal-layout" id="plano">
      <div>
        <div className="eyebrow">Um plano, sem surpresa</div>
        <h2 style={{marginTop:10}}>Seu mês de internet, claro desde o começo.</h2>
        <p className="lede" style={{fontSize:13}}>Escolha um período que combina com sua rotina. A validade começa conforme a configuração do operador no HotSpot.</p>
        <article className="plan-card" style={{marginTop:22}} data-testid="card-plano-30-dias">
          <div className="eyebrow">Plano disponível</div>
          <h2 style={{marginTop:12,marginBottom:0}}>{plans[0]?.name ?? 'ErnestoNet — 30 dias'}</h2>
          <div className="plan-price" style={{fontSize:25}}>{plans[0] ? `R$ ${(plans[0].priceCents/100).toFixed(2).replace('.',',')}` : 'Preço indisponível'}</div>
          <div className="plan-attrs"><span><Clock3 size={15}/> {plans[0]?.durationDays ?? 30} dias</span><span><Monitor size={15}/> Até {plans[0]?.maxDevices ?? 3} dispositivos</span></div>
          <p style={{fontSize:10,color:'hsl(var(--muted-foreground))',margin:'18px 0 0',position:'relative',zIndex:1}}>Preço e condições vigentes do plano.</p>
        </article>
      </div>
      <section className="panel form-panel">
        <div className="eyebrow">Acesso do cliente</div><h3 style={{marginTop:8}}>Entre na sua rede</h3>
        <p style={{fontSize:11,color:'hsl(var(--muted-foreground))',lineHeight:1.55}}>Acesse somente sua própria conta de cliente.</p>
        <div className="form-switch" role="tablist">
          <button className={`tab ${mode === 'entrar' ? 'active' : ''}`} onClick={() => {setMode('entrar');setMessage('');}} data-testid="tab-entrar">Entrar</button>
          <button className={`tab ${mode === 'cadastro' ? 'active' : ''}`} onClick={() => {setMode('cadastro');setMessage('');}} data-testid="tab-cadastro">Criar acesso</button>
        </div>
        <form onSubmit={submit}>
          {mode === 'cadastro' && <><label className="field">Seu nome<input name="name" required placeholder="Como podemos chamar você?" autoComplete="name" data-testid="input-nome"/></label><label className="field">E-mail<input name="email" type="email" required placeholder="voce@exemplo.com" autoComplete="email" data-testid="input-email"/></label></>}
          <label className="field">Usuário ou telefone<input name="username" required placeholder="Ex.: (11) 99999-0000" autoComplete="username" data-testid="input-usuario"/></label>
          <label className="field">Senha<input name="password" required type="password" placeholder="Sua senha do HotSpot" autoComplete={mode === 'entrar'?'current-password':'new-password'} data-testid="input-senha"/></label>
          <button type="submit" className="btn" style={{width:'100%',marginTop:4}} disabled={busy} data-testid="button-enviar-acesso">{busy?'Verificando…':mode === 'entrar'?'Entrar na internet':'Solicitar acesso'} <ArrowRight size={15}/></button>
        </form>
        {message && <div className="form-message" role="status" data-testid="status-form-demo">{message}</div>}
        <p style={{fontSize:9,color:'hsl(var(--muted-foreground))',lineHeight:1.5,margin:'13px 0 0'}}><LockKeyhole size={12} style={{verticalAlign:'middle',marginRight:5}}/>Seus dados ficam associados à sua conta.</p>
      </section>
    </section>
  </main></Shell>;
}

function ClientPage() {
  type Profile = {
    customer: {id:string;name:string;username:string;status:string;startsAt:string|null;expiresAt:string|null};
    subscription: {planId:string;plan:string;durationDays:number;maxDevices:number;status:string;expiresAt:string|null};
    payments: Array<{id:string;amountCents:number;status:string;createdAt:string;confirmedAt:string|null}>;
    devices: Array<{id:string;name:string|null;macAddress:string|null;active:boolean;registeredAt:string;lastSeenAt:string|null}>;
  };
  type PixPayment = {id:string;amountCents:number;provider:string;pixCopyPaste:string;qrCodeBase64:string};
  const [, navigate] = useLocation();
  const [profile, setProfile] = useState<Profile|null>(null);
  const [loading, setLoading] = useState(true);
  const [loginError, setLoginError] = useState('');
  const [payment, setPayment] = useState<PixPayment|null>(null);
  const [paymentError, setPaymentError] = useState('');
  const [paymentBusy, setPaymentBusy] = useState(false);
  const [busy, setBusy] = useState(false);
  async function loadProfile() {
    const response = await fetch('/api/customer/me', {credentials:'include'});
    if (!response.ok) {
      setProfile(null);
      return;
    }
    setProfile(await response.json() as Profile);
  }
  useEffect(() => {
    loadProfile()
      .catch(() => setProfile(null))
      .finally(() => setLoading(false));
  }, []);
  async function loginCustomer(event:FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setLoginError('');
    const form = new FormData(event.currentTarget);
    try {
      const response = await fetch('/api/customer/login', {
        method:'POST',
        headers:{'Content-Type':'application/json'},
        credentials:'include',
        body:JSON.stringify({
          username:String(form.get('username') ?? ''),
          password:String(form.get('password') ?? ''),
        }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || 'Não foi possível entrar.');
      await loadProfile();
    } catch (error) {
      setLoginError(error instanceof Error ? error.message : 'Falha ao entrar.');
    } finally {
      setBusy(false);
    }
  }
  async function logoutCustomer() {
    await fetch('/api/customer/logout', {method:'POST',credentials:'include'});
    setProfile(null);
    navigate('/');
  }
  async function createPixPayment() {
    setPaymentBusy(true);
    setPaymentError('');
    try {
      const response = await fetch('/api/payments/create', {
        method:'POST',
        headers:{'Content-Type':'application/json'},
        credentials:'include',
        body:JSON.stringify({planId:profile?.subscription.planId || 'ernestonet-30d'}),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || 'Não foi possível gerar o PIX.');
      setPayment(data.payment as PixPayment);
    } catch (error) {
      setPaymentError(error instanceof Error ? error.message : 'Falha ao criar cobrança.');
    } finally {
      setPaymentBusy(false);
    }
  }
  async function checkPixPayment() {
    if (!payment) return;
    setPaymentBusy(true);
    setPaymentError('');
    try {
      const response = await fetch(`/api/customer/payments/${encodeURIComponent(payment.id)}/check`, {
        method:'POST', credentials:'include',
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || 'Não foi possível confirmar o pagamento.');
      if (data.status === 'CONFIRMED') {
        setPayment(null);
        await loadProfile();
      } else {
        setPaymentError(`Pagamento ainda não confirmado pelo provedor (status: ${data.status}).`);
      }
    } catch (error) {
      setPaymentError(error instanceof Error ? error.message : 'Falha ao consultar pagamento.');
    } finally {
      setPaymentBusy(false);
    }
  }
  if (loading) {
    return <Shell><main className="page"><section className="panel">Carregando sua conta…</section></main></Shell>;
  }
  if (!profile) {
    return <Shell><main className="page"><section className="panel form-panel" style={{maxWidth:440,margin:'60px auto'}}>
      <div className="eyebrow">Área exclusiva do cliente</div><h2 style={{marginTop:9}}>Entre na sua conta</h2>
      <form onSubmit={loginCustomer}>
        <label className="field">Usuário<input name="username" required autoComplete="username"/></label>
        <label className="field">Senha<input name="password" type="password" required autoComplete="current-password"/></label>
        <button className="btn" type="submit" disabled={busy} style={{width:'100%'}}>{busy?'Entrando…':'Entrar'}</button>
      </form>
      {loginError && <div className="form-message" role="alert">{loginError}</div>}
      <p style={{fontSize:11,color:'hsl(var(--muted-foreground))'}}>Esta área mostra somente os dados da conta autenticada.</p>
    </section></main></Shell>;
  }
  const {customer,subscription,payments,devices} = profile;
  const date = (value:string|null) => value ? new Date(value).toLocaleDateString('pt-BR') : '—';
  return <Shell><main className="page">
    <div className="client-hero"><div><div className="eyebrow">Minha conta</div><h1 style={{fontSize:'clamp(33px,4.8vw,50px)'}}>Olá, {customer.name}.</h1><p className="lede" style={{fontSize:13,marginBottom:0}}>Aqui aparecem somente as informações vinculadas à sua conta.</p></div><button className="btn btn-outline btn-small" onClick={logoutCustomer}>Sair</button></div>
    <div className="client-grid">
      <section className="panel validity" data-testid="card-validade">
        <div className="eyebrow">Sua assinatura</div><h2>{subscription.plan || 'Nenhum plano'}</h2>
        <p>Status: {subscription.status || customer.status}</p>
        <div className="data-list"><div className="data-row"><span>Início</span><strong>{date(customer.startsAt)}</strong></div><div className="data-row"><span>Vencimento</span><strong>{date(subscription.expiresAt || customer.expiresAt)}</strong></div></div>
      </section>
      <section className="panel" data-testid="card-pagamento">
        <div className="eyebrow">Seus pagamentos</div><h2 style={{marginTop:12}}>Histórico</h2>
        {payments.length ? <div className="data-list">{payments.map(payment=><div className="data-row" key={payment.id}><span>{date(payment.createdAt)} · {payment.status}</span><strong>R$ {(payment.amountCents/100).toFixed(2).replace('.',',')}</strong></div>)}</div> : <p>Nenhum pagamento registrado.</p>}
        <button className="btn" type="button" disabled={paymentBusy} onClick={createPixPayment}>{paymentBusy?'Aguarde…':'Pagar por PIX'}</button>
        {payment && <div className="payment-qr" style={{marginTop:16}}>
          <p>PIX gerado por {payment.provider}. O acesso será liberado após confirmação do provedor.</p>
          {payment.qrCodeBase64 && <img alt="QR Code PIX" src={`data:image/png;base64,${payment.qrCodeBase64}`} style={{width:220,height:220,objectFit:'contain',background:'#fff',padding:8,borderRadius:8}}/>}
          <label className="field">PIX copia e cola<textarea readOnly value={payment.pixCopyPaste}/></label>
          <button className="btn btn-outline btn-small" type="button" disabled={paymentBusy} onClick={checkPixPayment}>Já paguei — conferir pagamento</button>
        </div>}
        {paymentError && <div className="form-message" role="alert">{paymentError}</div>}
      </section>
      <section className="panel" data-testid="card-dispositivos">
        <div className="eyebrow">Seus dispositivos</div><h2 style={{marginTop:11}}>Aparelhos vinculados</h2>
        <p style={{fontSize:11,color:'hsl(var(--muted-foreground))'}}>Limite do plano: {subscription.maxDevices || 0} dispositivos.</p>
        {devices.length ? <div className="slot-list">{devices.map(device=><div className="slot" key={device.id}><div className="slot-label"><span className="slot-icon"><Monitor size={15}/></span><span><strong>{device.name || device.macAddress || 'Dispositivo'}</strong><br/><span style={{color:'hsl(var(--muted-foreground))',fontSize:10}}>{device.active?'Ativo':'Inativo'}</span></span></div><span className="status">{device.macAddress || 'MAC indisponível'}</span></div>)}</div> : <p>Nenhum dispositivo cadastrado.</p>}
      </section>
      <section className="panel" data-testid="card-detalhes-conta">
        <div className="eyebrow">Seus dados</div><h2 style={{marginTop:11}}>Conta</h2>
        <div className="data-list"><div className="data-row"><span>Nome</span><strong>{customer.name}</strong></div><div className="data-row"><span>Usuário</span><strong>{customer.username}</strong></div><div className="data-row"><span>Status</span><strong>{customer.status}</strong></div></div>
      </section>
    </div>
  </main></Shell>;
}

type AdminRecord = Record<string, unknown>;
type AdminRecords = {
  customers: AdminRecord[];
  plans: AdminRecord[];
  payments: AdminRecord[];
  subscriptions: AdminRecord[];
  devices: AdminRecord[];
  logs: AdminRecord[];
};
type IntegrationState = Record<string, {
  implemented: boolean;
  configured?: boolean;
  credentialsPresent?: boolean;
  automatic?: boolean;
  status: string;
  detail?: string;
  configuration?: Record<string, boolean>;
  availableProviders?: Record<string,boolean>;
}>;

function AdminPage() {
  const [, navigate] = useLocation();
  const [section,setSection] = useState('Visão geral');
  const [authLoading,setAuthLoading] = useState(true);
  const [authUser,setAuthUser] = useState<{username:string;role:string}|null>(null);
  const [loginError,setLoginError] = useState('');
  const [dataError,setDataError] = useState('');
  const [reloadKey,setReloadKey] = useState(0);
  const [records,setRecords] = useState<AdminRecords|null>(null);
  const [integrations,setIntegrations] = useState<IntegrationState|null>(null);
  const [dashboard,setDashboard] = useState<{
    totals: {
      customers:number;
      activeCustomers:number;
      expiredCustomers:number;
      blockedCustomers:number;
      payments:number;
      confirmedPayments:number;
      pendingPayments:number;
      subscriptions:number;
      devices:number;
    };
  } | null>(null);
  useEffect(() => {
    fetch('/api/auth/me', { credentials: 'include' })
      .then(async (response) => {
        if (!response.ok) return null;
        const data = await response.json();
        return data.user as {username:string;role:string};
      })
      .then((user) => setAuthUser(user))
      .catch(() => setAuthUser(null))
      .finally(() => setAuthLoading(false));
  }, []);
  useEffect(() => {
    if (!authUser) {
      setDashboard(null);
      setRecords(null);
      setIntegrations(null);
      return;
    }
    setDataError('');
    Promise.all([
      fetch('/api/admin/dashboard', {credentials:'include'}),
      fetch('/api/admin/records', {credentials:'include'}),
      fetch('/api/admin/integrations', {credentials:'include'}),
    ]).then(async ([dashboardResponse, recordsResponse, integrationsResponse]) => {
      if (!dashboardResponse.ok || !recordsResponse.ok || !integrationsResponse.ok) {
        throw new Error('Não foi possível carregar dados reais do sistema.');
      }
      const [dashboardData, recordsData, integrationData] = await Promise.all([
        dashboardResponse.json(), recordsResponse.json(), integrationsResponse.json(),
      ]);
      setDashboard(dashboardData);
      setRecords(recordsData);
      setIntegrations(integrationData);
    }).catch((error) => {
      setDataError(error instanceof Error ? error.message : 'Falha ao carregar o painel.');
    });
  }, [authUser,reloadKey]);
  async function loginAdmin(event:FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setLoginError('');
    const form = new FormData(event.currentTarget);
    try {
      const response = await fetch('/api/admin/login', {
        method:'POST',
        headers:{'Content-Type':'application/json'},
        credentials:'include',
        body:JSON.stringify({
          username:String(form.get('adminUsername') ?? ''),
          password:String(form.get('adminPassword') ?? ''),
        }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || 'Não foi possível entrar.');
      setAuthUser(data.user);
      navigate('/admin');
    } catch (error) {
      setLoginError(error instanceof Error ? error.message : 'Falha ao entrar.');
    }
  }
  async function logoutAdmin() {
    await fetch('/api/admin/logout', { method:'POST', credentials:'include' });
    setAuthUser(null);
  }
  if (authLoading) {
    return <Shell><main className="page"><section className="panel" style={{maxWidth:520,margin:'80px auto'}}>Verificando sessão segura…</section></main></Shell>;
  }
  if (!authUser) {
    return <Shell><main className="page"><section className="panel" style={{maxWidth:420,margin:'70px auto'}}>
      <div className="eyebrow">Área administrativa</div><h2 style={{marginTop:9}}>Entrar na operação</h2>
      <form onSubmit={loginAdmin}>
        <label className="field">Usuário<input name="adminUsername" required autoComplete="username" placeholder="Usuário administrativo"/></label>
        <label className="field">Senha<input name="adminPassword" required type="password" autoComplete="current-password" placeholder="Senha"/></label>
        <button className="btn" type="submit" style={{width:'100%',marginTop:8}}>Entrar com segurança</button>
      </form>
      {loginError && <div className="form-message" role="alert">{loginError}</div>}
    </section></main></Shell>;
  }
  const navIcon = (name:string) => {
    if (name === 'Clientes') return <Users size={15}/>;
    if (name === 'Planos') return <CreditCard size={15}/>;
    if (name === 'Pagamentos') return <CreditCard size={15}/>;
    if (name === 'Assinaturas') return <Activity size={15}/>;
    if (name === 'Dispositivos') return <Monitor size={15}/>;
    if (name === 'Usuários online') return <Wifi size={15}/>;
    if (name === 'MikroTik') return <RouterIcon size={15}/>;
    if (name === 'Logs') return <ListFilter size={15}/>;
    return <Gauge size={15}/>;
  };
  return <Shell><main className="page">
    <div className="section-head"><div><div className="eyebrow">Painel administrativo · {authUser.role}</div><h1 style={{fontSize:'clamp(34px,4.5vw,48px)',marginBottom:8}}>Operação</h1><p style={{fontSize:12,color:'hsl(var(--muted-foreground))',margin:0}}>Sessão autenticada como {authUser.username}.</p></div><div style={{display:'flex',gap:8,alignItems:'center'}}><span className="demo-tag" data-testid="tag-admin-demo">Backend protegido</span><button className="btn btn-outline btn-small" type="button" onClick={logoutAdmin}>Sair</button></div></div>
    <div className="admin-layout">
      <aside className="admin-sidebar" aria-label="Seções do painel"><div className="side-title">Painel de controle</div>{adminSections.map((name)=><button key={name} className={`side-item ${section===name?'active':''}`} onClick={()=>setSection(name)} data-testid={`tab-admin-${name.toLowerCase().replaceAll(' ','-')}`}>{navIcon(name)}{name}</button>)}</aside>
      <div className="admin-content">
        {dataError && <div className="form-message" role="alert">{dataError}</div>}
        {!dataError && !dashboard && <section className="panel">Carregando dados do sistema…</section>}
        {dashboard && <div className="metric-grid">
          <Metric label="CLIENTES" value={String(dashboard?.totals.customers ?? 0)} foot="total cadastrado" icon={<Users size={14}/>}/>
          <Metric label="CLIENTES ATIVOS" value={String(dashboard?.totals.activeCustomers ?? 0)} foot={`${dashboard?.totals.blockedCustomers ?? 0} bloqueados · ${dashboard?.totals.expiredCustomers ?? 0} vencidos`} icon={<Wifi size={14}/>}/>
          <Metric label="PAGAMENTOS" value={String(dashboard?.totals.pendingPayments ?? 0)} foot="pendentes · dados do banco" icon={<CreditCard size={14}/>}/>
          <Metric label="ASSINATURAS" value={String(dashboard.totals.subscriptions)} foot="registros persistidos" icon={<Activity size={14}/>}/>
        </div>}
        {records && section === 'Visão geral' && <Overview dashboard={dashboard} onSelect={setSection}/>}
        {records && section === 'Clientes' && <AdminCustomersTable rows={records.customers} onChanged={()=>setReloadKey(key=>key+1)}/>}
        {records && section === 'Planos' && <AdminPlansTable rows={records.plans} onChanged={()=>setReloadKey(key=>key+1)}/>}
        {records && section === 'Pagamentos' && <RecordTable title="Pagamentos" rows={records.payments} columns={[['customer','Cliente'],['provider','Provedor'],['providerReference','Referência'],['amountCents','Valor (centavos)'],['status','Status'],['createdAt','Criado em'],['confirmedAt','Confirmado em']]}/>}
        {records && section === 'Assinaturas' && <RecordTable title="Assinaturas" rows={records.subscriptions} columns={[['customer','Cliente'],['plan','Plano'],['status','Status'],['startsAt','Início'],['expiresAt','Vencimento'],['createdAt','Criada em']]}/>}
        {records && section === 'Dispositivos' && <RecordTable title="Dispositivos cadastrados" rows={records.devices} columns={[['customer','Cliente'],['device','Identificação'],['macAddress','MAC'],['ipAddress','IP'],['active','Ativo'],['registeredAt','Cadastro'],['lastSeenAt','Última conexão']]}/>}
        {section === 'Usuários online' && <section className="panel"><div className="eyebrow">Sessões HotSpot</div><h2 style={{marginTop:9}}>Usuários online</h2><p>Não há integração RouterOS ativa para consultar sessões online. Nenhum dado de sessão é apresentado.</p></section>}
        {integrations && section === 'MikroTik' && <IntegrationPanel title="RouterOS / MikroTik" data={integrations.routeros}/>}
        {records && section === 'Logs' && <RecordTable title="Eventos registrados" rows={records.logs} columns={[['createdAt','Data'],['actorType','Ator'],['action','Ação'],['entityType','Entidade'],['entityId','ID'],['ipAddress','IP'],['details','Detalhes']]}/>}
        {integrations && section === 'Configurações' && <section className="panel"><div className="eyebrow">Prontidão real</div><h2 style={{marginTop:9}}>Integrações e operação</h2><div className="integration-grid">{Object.entries(integrations).map(([name,item])=><IntegrationCard key={name} name={name} data={item}/>)}</div></section>}
      </div>
    </div>
  </main></Shell>;
}

function Metric({label,value,foot,icon}:{label:string;value:string;foot:string;icon:ReactNode}) {
  return <div className="metric-card" data-testid={`metric-${label.toLowerCase().replaceAll(' ','-')}`}><div style={{display:'flex',justifyContent:'space-between',color:'hsl(var(--primary))'}}><span className="metric-label">{label}</span>{icon}</div><div className="metric-value">{value}</div><div className="metric-foot">{foot}</div></div>;
}
function Overview({dashboard,onSelect}:{dashboard:{totals:{customers:number;activeCustomers:number;expiredCustomers:number;blockedCustomers:number;payments:number;confirmedPayments:number;pendingPayments:number;subscriptions:number;devices:number}}|null;onSelect:(s:string)=>void}) {
  const totals = dashboard?.totals;
  return <><section className="panel" style={{marginBottom:15}}><div className="section-head" style={{marginBottom:5}}><div><div className="eyebrow">Visão da operação</div><h2 style={{marginTop:8}}>Resumo do banco local</h2></div><span className="status"><span className="local-dot"/> SQLite</span></div><div className="data-list"><div className="data-row"><span>Clientes cadastrados</span><strong>{totals?.customers ?? '—'}</strong></div><div className="data-row"><span>Assinaturas</span><strong>{totals?.subscriptions ?? '—'}</strong></div><div className="data-row"><span>Pagamentos confirmados</span><strong>{totals?.confirmedPayments ?? '—'}</strong></div><div className="data-row"><span>Dispositivos cadastrados</span><strong>{totals?.devices ?? '—'}</strong></div></div></section><section className="panel"><div className="section-head" style={{marginBottom:4}}><div><div className="eyebrow">Consultas</div><h2 style={{marginTop:8}}>Dados operacionais</h2></div></div><div className="table-tools"><button className="btn btn-outline btn-small" onClick={()=>onSelect('Clientes')}><Users size={14}/> Clientes</button><button className="btn btn-outline btn-small" onClick={()=>onSelect('MikroTik')}><RouterIcon size={14}/> Integração MikroTik</button><button className="btn btn-outline btn-small" onClick={()=>onSelect('Configurações')}><Wrench size={14}/> Prontidão</button></div></section></>;
}

function RecordTable({title,rows,columns}:{title:string;rows:AdminRecord[];columns:Array<[string,string]>}) {
  return <section className="panel"><div className="eyebrow">Registros persistidos</div><h2 style={{marginTop:9}}>{title}</h2><div className="table-wrap"><table><thead><tr>{columns.map(([,label])=><th key={label}>{label}</th>)}</tr></thead><tbody>{rows.length ? rows.map((row,index)=><tr key={String(row.id ?? index)}>{columns.map(([key])=><td key={key}>{formatRecordValue(key,row[key])}</td>)}</tr>) : <tr><td colSpan={columns.length}>Nenhum registro encontrado no banco.</td></tr>}</tbody></table></div></section>;
}

function AdminCustomersTable({rows,onChanged}:{rows:AdminRecord[];onChanged:()=>void}) {
  const [busyID,setBusyID] = useState('');
  const [error,setError] = useState('');
  async function setBlocked(id:string,blocked:boolean) {
    setBusyID(id);
    setError('');
    try {
      const response = await fetch(`/api/admin/customers/${encodeURIComponent(id)}/block`, {
        method:'PATCH',
        headers:{'Content-Type':'application/json'},
        credentials:'include',
        body:JSON.stringify({blocked}),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || 'Não foi possível atualizar o cliente.');
      onChanged();
    } catch (actionError) {
      setError(actionError instanceof Error ? actionError.message : 'Falha ao atualizar o cliente.');
    } finally {
      setBusyID('');
    }
  }
  async function removeCustomer(id:string,name:string) {
    if (!window.confirm(`Remover ${name} e seus pagamentos, assinaturas e dispositivos? Esta ação não pode ser desfeita.`)) return;
    setBusyID(id);
    setError('');
    try {
      const response = await fetch(`/api/admin/customers/${encodeURIComponent(id)}`, {
        method:'DELETE',
        credentials:'include',
      });
      if (!response.ok) {
        const data = await response.json();
        throw new Error(data.error || 'Não foi possível remover o cliente.');
      }
      onChanged();
    } catch (actionError) {
      setError(actionError instanceof Error ? actionError.message : 'Falha ao remover o cliente.');
    } finally {
      setBusyID('');
    }
  }
  return <section className="panel"><div className="eyebrow">Registros persistidos</div><h2 style={{marginTop:9}}>Clientes</h2>{error && <div className="form-message" role="alert">{error}</div>}<div className="table-wrap"><table><thead><tr><th>Nome</th><th>Usuário</th><th>Telefone</th><th>Status</th><th>Dispositivos</th><th>Vencimento</th><th>Ações</th></tr></thead><tbody>{rows.length ? rows.map(row=>{
    const id = String(row.id);
    const name = String(row.name ?? 'Cliente');
    const blocked = row.status === 'BLOCKED';
    return <tr key={id}><td>{name}</td><td>{String(row.username ?? '—')}</td><td>{formatRecordValue('phone',row.phone)}</td><td>{String(row.status ?? '—')}</td><td>{String(row.deviceCount ?? 0)}</td><td>{formatRecordValue('expiresAt',row.expiresAt)}</td><td><div className="table-tools"><button className="btn btn-outline btn-small" disabled={busyID===id} onClick={()=>setBlocked(id,!blocked)}>{busyID===id?'Salvando…':blocked?'Desbloquear':'Bloquear'}</button><button className="btn btn-outline btn-small" disabled={busyID===id} onClick={()=>removeCustomer(id,name)}>Remover</button></div></td></tr>;
  }) : <tr><td colSpan={7}>Nenhum cliente cadastrado.</td></tr>}</tbody></table></div></section>;
}

function AdminPlansTable({rows,onChanged}:{rows:AdminRecord[];onChanged:()=>void}) {
  const [prices,setPrices] = useState<Record<string,string>>({});
  const [busyID,setBusyID] = useState('');
  const [message,setMessage] = useState('');
  const [error,setError] = useState('');
  useEffect(() => {
    const next:Record<string,string> = {};
    for (const row of rows) {
      next[String(row.id)] = (Number(row.priceCents ?? 0)/100).toFixed(2);
    }
    setPrices(next);
  }, [rows]);
  async function savePrice(id:string) {
    const raw = prices[id]?.trim().replace(',','.');
    const value = Number(raw);
    if (!raw || !Number.isFinite(value) || value < 0 || !/^\d+(\.\d{1,2})?$/.test(raw)) {
      setError('Informe um preço válido, com até duas casas decimais.');
      setMessage('');
      return;
    }
    setBusyID(id);
    setError('');
    setMessage('');
    try {
      const response = await fetch(`/api/admin/plans/${encodeURIComponent(id)}`, {
        method:'PATCH',
        headers:{'Content-Type':'application/json'},
        credentials:'include',
        body:JSON.stringify({priceCents:Math.round(value*100)}),
      });
      const contentType = response.headers.get('content-type') ?? '';
      if (!contentType.includes('application/json')) {
        throw new Error('O servidor não respondeu pela API do ErnestoNet. Verifique se o backend está em execução e se o proxy /api está configurado.');
      }
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || 'Não foi possível salvar o preço.');
      setMessage('Preço atualizado. O novo valor será usado nas próximas cobranças.');
      onChanged();
    } catch (saveError) {
      setError(saveError instanceof Error ? saveError.message : 'Falha ao atualizar o preço.');
    } finally {
      setBusyID('');
    }
  }
  return <section className="panel"><div className="eyebrow">Planos cadastrados</div><h2 style={{marginTop:9}}>Preços</h2><p>Altere o preço diretamente no sistema. Cobranças já criadas mantêm o valor original; as próximas usam o novo valor.</p>{message && <div className="form-message" role="status">{message}</div>}{error && <div className="form-message" role="alert">{error}</div>}<div className="table-wrap"><table><thead><tr><th>Plano</th><th>Duração</th><th>Dispositivos</th><th>Preço (R$)</th><th>Ação</th></tr></thead><tbody>{rows.length ? rows.map(row=>{
    const id = String(row.id);
    return <tr key={id}><td>{String(row.name ?? '—')}</td><td>{String(row.durationDays ?? '—')} dias</td><td>{String(row.maxDevices ?? '—')}</td><td><label className="field" style={{margin:0}}><span className="sr-only">Preço em reais para {String(row.name ?? 'plano')}</span><input type="number" min="0" step="0.01" value={prices[id] ?? ''} onChange={event=>setPrices(current=>({...current,[id]:event.target.value}))}/></label></td><td><button className="btn btn-outline btn-small" type="button" disabled={busyID===id} onClick={()=>savePrice(id)}>{busyID===id?'Salvando…':'Salvar preço'}</button></td></tr>;
  }) : <tr><td colSpan={5}>Nenhum plano cadastrado.</td></tr>}</tbody></table></div></section>;
}

function formatRecordValue(key:string,value:unknown) {
  if (value === null || value === undefined || value === '') return '—';
  if (key === 'active') return value === true || value === 1 ? 'Sim' : 'Não';
  if (key === 'priceCents' || key === 'amountCents') return `R$ ${(Number(value)/100).toFixed(2).replace('.',',')}`;
  if (typeof value === 'string' && (key.endsWith('At') || key === 'createdAt')) {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString('pt-BR');
  }
  return String(value);
}

function IntegrationPanel({title,data}:{title:string;data:IntegrationState[string]|undefined}) {
  if (!data) return <section className="panel"><h2>{title}</h2><p>Status da integração indisponível.</p></section>;
  return <section className="panel"><div className="eyebrow">Estado informado pelo backend</div><h2 style={{marginTop:9}}>{title}</h2><p>{data.status}</p><div className="data-list"><div className="data-row"><span>Implementada</span><strong>{data.implemented?'Sim':'Não'}</strong></div><div className="data-row"><span>Configurada</span><strong>{data.configured?'Sim':'Não'}</strong></div></div></section>;
}

function IntegrationCard({name,data}:{name:string;data:IntegrationState[string]}) {
  const title = ({sqlite:'SQLite local',payments:'Pagamentos / PIX',routeros:'RouterOS / MikroTik',expiration:'Expiração',backup:'Backup'} as Record<string,string>)[name] ?? name;
  return <article className="panel"><div className="eyebrow">{title}</div><h3 style={{marginTop:8}}>{data.implemented?'Implementada':'Pendente'}</h3><p style={{fontSize:12,lineHeight:1.55}}>{data.status}</p>{data.detail && <p style={{fontSize:11}}>{data.detail}</p>}{data.configured !== undefined && <div className="data-row"><span>Configuração preenchida</span><strong>{data.configured?'Sim':'Não'}</strong></div>}{data.credentialsPresent !== undefined && <div className="data-row"><span>Credenciais preenchidas</span><strong>{data.credentialsPresent?'Sim':'Não'}</strong></div>}{data.automatic !== undefined && <div className="data-row"><span>Automática</span><strong>{data.automatic?'Sim':'Não'}</strong></div>}{data.configuration && <div className="data-list">{Object.entries(data.configuration).map(([key,value])=><div className="data-row" key={key}><span>{key}</span><strong>{value?'Configurado':'Ausente'}</strong></div>)}</div>}{data.availableProviders && <div className="data-list">{Object.entries(data.availableProviders).map(([key,value])=><div className="data-row" key={key}><span>{key}</span><strong>{value?'Adaptador disponível':'Adaptador pendente'}</strong></div>)}</div>}</article>;
}

function InstallPage() {
  const [authState, setAuthState] = useState<'loading'|'allowed'|'denied'>('loading');
  useEffect(() => {
    fetch('/api/auth/me', { credentials: 'include' })
      .then(async (response) => response.ok ? response.json() : null)
      .then((data) => setAuthState(data?.user?.role ? 'allowed' : 'denied'))
      .catch(() => setAuthState('denied'));
  }, []);
  if (authState === 'loading') {
    return <Shell><main className="page"><section className="panel" style={{maxWidth:520,margin:'80px auto'}}>Verificando autorização…</section></main></Shell>;
  }
  if (authState !== 'allowed') {
    return <NotFound />;
  }
  return <Shell><main className="page">
    <div className="eyebrow">MikroTik-only · guia do operador</div><h1 style={{maxWidth:760}}>Instalação e configuração</h1><p className="lede">O backend oferece integração por REST HTTPS e provedores de pagamento no servidor. A operação depende das credenciais e do ambiente configurados, e ainda precisa ser validada no equipamento real antes de produção.</p>
    <div className="warning-panel" style={{marginTop:26}} data-testid="notice-sem-integracao"><strong>Antes de começar:</strong> esta página não aplica configurações no roteador. Consulte a prontidão das integrações no painel e faça testes controlados no MikroTik antes de atender clientes.</div>
    <div className="install-grid">
      <section className="panel"><div className="eyebrow">Checklist de instalação</div><h2 style={{marginTop:9}}>Preparar com cuidado</h2>
        {['Defina o perfil de velocidade, limite de sessões e política de validade no RouterOS.','Crie e teste o servidor HotSpot em uma rede isolada antes de atender clientes.','Adapte os arquivos estáticos ao diretório e às variáveis de HotSpot disponíveis na sua versão.','Configure DNS, certificado e redirecionamento do portal conforme a rede local.','Documente suporte, regras de renovação, privacidade e retenção de dados.'].map((text,i)=><div className="check-item" key={text} data-testid={`checklist-item-${i+1}`}><span className="check-num">0{i+1}</span><span>{text}</span></div>)}
      </section>
      <section className="panel"><div className="eyebrow">Onde os arquivos vivem</div><h2 style={{marginTop:9}}>Portal estático HotSpot</h2><p style={{fontSize:12,lineHeight:1.7,color:'hsl(var(--muted-foreground))'}}>Esta prévia React não é instalada no MikroTik. O pacote para download abaixo inclui as páginas HTML/CSS do HotSpot, scripts RouterOS e um README com o procedimento de instalação.</p>
        <pre className="code-block" data-testid="code-exemplo-routeros"><code>{`# Exemplo de inspeção no terminal RouterOS\n/ip hotspot print\n/ip hotspot profile print\n\n# Revise antes de qualquer mudança:\n# servidor · perfil · arquivos · regras locais`}</code></pre>
        <p style={{fontSize:10,color:'hsl(var(--muted-foreground))',marginBottom:0}}>Comandos acima são exemplos de leitura; revise a documentação oficial e seu ambiente.</p>
      </section>
      <section className="panel"><div className="eyebrow">Requer terminal RouterOS</div><h2 style={{marginTop:9}}>Configuração fora do browser</h2>
        {['Criar ou revisar interfaces, bridge, DHCP, DNS e firewall.','Habilitar HotSpot, configurar perfil, diretório de arquivos e política de login.','Definir usuários/perfis, limites de sessão e contabilização ou RADIUS.','Importar arquivos estáticos e testar redirecionamento em dispositivos reais.'].map((x,i)=><div className="check-item" key={x} data-testid={`terminal-item-${i+1}`}><Wrench size={15} color="hsl(var(--accent))"/><span>{x}</span></div>)}
      </section>
      <section className="panel"><div className="eyebrow">Integrações à parte</div><h2 style={{marginTop:9}}>Mapeamento por provedor</h2>
        {['Mercado Pago PIX: cria cobrança/QR e consulta o status diretamente na API; requer token privado no backend.','InfinitePay: adaptador ainda pendente; não selecione até implementar e validar com a API oficial.','RouterOS: REST HTTPS prepara usuários HotSpot, libera após pagamento e bloqueia/desconecta ao bloquear ou expirar.','Expiração: verificação automática a cada minuto quando RouterOS está configurado.','Nunca coloque senha de roteador, chave PIX ou token em HTML, JavaScript ou localStorage.'].map((x,i)=><div className="check-item" key={x} data-testid={`integracao-item-${i+1}`}><LockKeyhole size={15} color="hsl(var(--primary))"/><span>{x}</span></div>)}
      </section>
    </div>
    <div style={{display:'flex',gap:10,flexWrap:'wrap',marginTop:24}}><a className="btn" href={`${import.meta.env.BASE_URL}ernestonet-mikrotik-kit.zip`} download data-testid="link-download-routeros-kit">Baixar arquivos HotSpot e scripts <ArrowRight size={14}/></a><Link href="/admin" className="btn btn-outline" data-testid="button-voltar-admin">Voltar ao painel</Link><Link href="/" className="btn btn-outline" data-testid="button-ver-portal">Ver prévia do portal</Link></div>
  </main></Shell>;
}

function Router() {
  return <RoutedErrorBoundary><Switch>
    <Route path="/" component={AppPage}/>
    <Route path="/cliente" component={ClientPage}/>
    <Route path="/admin" component={AdminPage}/>
    <Route path="/admin/login" component={AdminPage}/>
    <Route path="/instalacao" component={InstallPage}/>
    <Route component={NotFound}/>
  </Switch></RoutedErrorBoundary>;
}
function RoutedErrorBoundary({children}:{children:ReactNode}) {
  const [location] = useLocation();
  return <ErrorBoundary resetKey={location}>{children}</ErrorBoundary>;
}
function App() {
  return <QueryClientProvider client={queryClient}><TooltipProvider><WouterRouter base={import.meta.env.BASE_URL.replace(/\/$/,'')}><Router/></WouterRouter><Toaster/></TooltipProvider></QueryClientProvider>;
}
export default App;
