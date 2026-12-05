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
const adminSections = ['Visão geral', 'Clientes', 'Planos', 'Pagamentos', 'Assinaturas', 'Dispositivos', 'Usuários online', 'MikroTik', 'Logs'];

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
          ? { name: String(form.get('name') ?? ''), username, password, planId: plans[0]?.id }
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
          <h2 style={{marginTop:12,marginBottom:0}}>ErnestoNet — 30 dias</h2>
          <div className="plan-price" style={{fontSize:25}}>Preço configurável<small> no arquivo de configuração</small></div>
          <div className="plan-attrs"><span><Clock3 size={15}/> 30 dias</span><span><Monitor size={15}/> Até 3 sessões simultâneas</span></div>
          <p style={{fontSize:10,color:'hsl(var(--muted-foreground))',margin:'18px 0 0',position:'relative',zIndex:1}}>O preço deste modelo não é carregado pelo portal HotSpot e precisa de uma integração própria.</p>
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
          {mode === 'cadastro' && <label className="field">Seu nome<input name="name" required placeholder="Como podemos chamar você?" autoComplete="name" data-testid="input-nome"/></label>}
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
    subscription: {plan:string;durationDays:number;maxDevices:number;status:string;expiresAt:string|null};
    payments: Array<{id:string;amountCents:number;status:string;createdAt:string;confirmedAt:string|null}>;
    devices: Array<{id:string;name:string|null;macAddress:string|null;active:boolean;registeredAt:string;lastSeenAt:string|null}>;
  };
  const [, navigate] = useLocation();
  const [profile, setProfile] = useState<Profile|null>(null);
  const [loading, setLoading] = useState(true);
  const [loginError, setLoginError] = useState('');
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

const customers = [
  {name:'Marina Oliveira',user:'marina.demo',plan:'30 dias',status:'Ativo',last:'Hoje, 09:42'},
  {name:'João Pedro Santos',user:'joao.demo',plan:'30 dias',status:'Ativo',last:'Hoje, 08:17'},
  {name:'Lúcia Ferreira',user:'lucia.demo',plan:'30 dias',status:'Aguardando',last:'Ontem, 20:31'},
  {name:'Rafael Costa',user:'rafael.demo',plan:'30 dias',status:'Expirado',last:'18 mai, 18:04'},
];

function AdminPage() {
  const [, navigate] = useLocation();
  const [section,setSection] = useState('Visão geral');
  const [filter,setFilter] = useState('Todos');
  const [query,setQuery] = useState('');
  const [notice,setNotice] = useState('');
  const [authLoading,setAuthLoading] = useState(true);
  const [authUser,setAuthUser] = useState<{username:string;role:string}|null>(null);
  const [loginError,setLoginError] = useState('');
  const [dashboard,setDashboard] = useState<{
    totals: {
      customers:number;
      activeCustomers:number;
      expiredCustomers:number;
      blockedCustomers:number;
      activeSessions:number;
      payments:number;
      confirmedPayments:number;
      pendingPayments:number;
      routers:number;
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
      return;
    }
    fetch('/api/admin/dashboard', { credentials:'include' })
      .then(async (response) => response.ok ? response.json() : null)
      .then((data) => setDashboard(data))
      .catch(() => setDashboard(null));
  }, [authUser]);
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
  const filtered = customers.filter(c => (filter === 'Todos' || c.status === filter) && `${c.name} ${c.user}`.toLowerCase().includes(query.toLowerCase()));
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
        <div className="metric-grid">
          <Metric label="CLIENTES" value={String(dashboard?.totals.customers ?? 0)} foot="total cadastrado" icon={<Users size={14}/>}/>
          <Metric label="ATIVOS AGORA" value={String(dashboard?.totals.activeCustomers ?? 0)} foot={`${dashboard?.totals.blockedCustomers ?? 0} bloqueados · ${dashboard?.totals.expiredCustomers ?? 0} vencidos`} icon={<Wifi size={14}/>}/>
          <Metric label="PAGAMENTOS" value={String(dashboard?.totals.pendingPayments ?? 0)} foot="pendentes · dados do banco" icon={<CreditCard size={14}/>}/>
          <Metric label="ROTEADORES" value={`${dashboard?.totals.routers ?? 0}`} foot="roteadores cadastrados" icon={<RouterIcon size={14}/>}/>
        </div>
        {section === 'Visão geral' && <Overview onSelect={setSection}/>}
        {section === 'Clientes' && <section className="panel"><div className="section-head" style={{marginBottom:10}}><div><div className="eyebrow">Base de demonstração</div><h2 style={{marginTop:8}}>Clientes</h2></div><span className="demo-tag">4 exemplos</span></div><CustomerTools query={query} setQuery={setQuery} filter={filter} setFilter={setFilter}/><CustomerTable rows={filtered}/></section>}
        {section === 'Planos' && <section className="panel"><div className="eyebrow">Oferta ilustrativa</div><h2 style={{marginTop:9}}>Planos</h2><div className="data-list"><div className="data-row"><span>Nome</span><strong>ErnestoNet — 30 dias</strong></div><div className="data-row"><span>Validade comercial</span><strong>30 dias corridos (não automatizados)</strong></div><div className="data-row"><span>Limite do perfil HotSpot</span><strong>3 sessões simultâneas</strong></div><div className="data-row"><span>Preço</span><strong>Configurável no arquivo-modelo</strong></div></div><p className="form-message">A edição de planos não está conectada ao RouterOS ou a uma base real.</p></section>}
        {section === 'Pagamentos' && <section className="panel"><div className="eyebrow">Conciliação demonstrativa</div><h2 style={{marginTop:9}}>Pagamentos</h2><p style={{fontSize:11,color:'hsl(var(--muted-foreground))'}}>Nenhuma cobrança ou confirmação real é processada nesta tela.</p><div className="table-wrap"><table><thead><tr><th>Cliente</th><th>Período</th><th>Valor demo</th><th>Estado ilustrativo</th></tr></thead><tbody><tr><td>Marina Oliveira</td><td>30 dias</td><td>Configurável</td><td><span className="status pending">Aguardando</span></td></tr><tr><td>João Pedro Santos</td><td>30 dias</td><td>Configurável</td><td><span className="status">Exemplo pago</span></td></tr><tr><td>Lúcia Ferreira</td><td>30 dias</td><td>Configurável</td><td><span className="status pending">Aguardando</span></td></tr></tbody></table></div><div className="warning-panel" style={{marginTop:18}}>Não cole chaves, tokens ou segredos PIX nesta interface. Integração de pagamento exige backend e mapeamento do provedor.</div></section>}
        {section === 'Assinaturas' && <section className="panel"><div className="eyebrow">Vínculos ilustrativos</div><h2 style={{marginTop:9}}>Assinaturas</h2><CustomerTable rows={customers}/></section>}
        {section === 'Dispositivos' && <section className="panel"><div className="eyebrow">Limite por plano</div><h2 style={{marginTop:9}}>Dispositivos</h2><p className="lede" style={{fontSize:12}}>Slots abaixo são exemplos visuais. A lista real depende da associação de sessões HotSpot no RouterOS.</p><div className="slot-list"><div className="slot"><div className="slot-label"><span className="slot-icon"><Smartphone size={15}/></span>Marina · celular demo</div><span className="status">Exemplo online</span></div><div className="slot"><div className="slot-label"><span className="slot-icon"><Laptop size={15}/></span>Marina · notebook demo</div><span className="status">Exemplo online</span></div><div className="slot"><div className="slot-label"><span className="slot-icon"><Smartphone size={15}/></span>João · celular demo</div><span className="status pending">Slot 1 de 2</span></div></div></section>}
        {section === 'Usuários online' && <section className="panel"><div className="eyebrow">Sessões HotSpot</div><h2 style={{marginTop:9}}>Usuários online</h2><div className="warning-panel">Sem consulta ao MikroTik. A lista abaixo não representa sessões ativas de verdade.</div><div className="table-wrap"><table><thead><tr><th>Usuário demo</th><th>Endereço exemplo</th><th>Tempo fictício</th><th>Estado</th></tr></thead><tbody><tr><td>marina.demo</td><td>192.168.88.24</td><td>01:24:18</td><td><span className="status pending">Apenas exemplo</span></td></tr><tr><td>joao.demo</td><td>192.168.88.31</td><td>00:37:06</td><td><span className="status pending">Apenas exemplo</span></td></tr></tbody></table></div></section>}
        {section === 'MikroTik' && <section className="panel"><div className="eyebrow">Conectividade</div><h2 style={{marginTop:9}}>MikroTik status</h2><div className="router-card"><div className="router-glyph"><RouterIcon size={21}/></div><div className="router-meta"><strong>RouterOS · não conectado</strong><span>Sem host, credencial ou chamada de rede configurada.</span></div><span className="status pending">Desconectado</span></div><div className="data-list" style={{marginTop:14}}><div className="data-row"><span>Modo atual</span><strong>Prévia local</strong></div><div className="data-row"><span>RouterOS API</span><strong>Não configurada</strong></div><div className="data-row"><span>HotSpot / RADIUS</span><strong>Sem leitura</strong></div></div><button className="btn btn-outline btn-small" style={{marginTop:18}} onClick={()=>setNotice('Sem conexão: nenhuma verificação foi executada.')} data-testid="button-verificar-router"><Activity size={14}/> Verificar conexão</button></section>}
        {section === 'Logs' && <section className="panel"><div className="eyebrow">Eventos da demonstração</div><h2 style={{marginTop:9}}>Logs</h2><LogRows/></section>}
        {notice && <div className="form-message" role="status" data-testid="status-admin-notice">{notice}</div>}
      </div>
    </div>
  </main></Shell>;
}

function Metric({label,value,foot,icon}:{label:string;value:string;foot:string;icon:ReactNode}) {
  return <div className="metric-card" data-testid={`metric-${label.toLowerCase().replaceAll(' ','-')}`}><div style={{display:'flex',justifyContent:'space-between',color:'hsl(var(--primary))'}}><span className="metric-label">{label}</span>{icon}</div><div className="metric-value">{value}</div><div className="metric-foot">{foot}</div></div>;
}
function Overview({onSelect}:{onSelect:(s:string)=>void}) {
  return <><section className="panel" style={{marginBottom:15}}><div className="section-head" style={{marginBottom:5}}><div><div className="eyebrow">Visão da operação</div><h2 style={{marginTop:8}}>Resumo operacional</h2></div><span className="status pending"><span className="local-dot"/> Dados do banco</span></div><div className="data-list"><div className="data-row"><span>Clientes cadastrados</span><strong>Indicador no painel superior</strong></div><div className="data-row"><span>Pagamentos</span><strong>Status registrado no banco</strong></div><div className="data-row"><span>MikroTik</span><strong>Consulta disponível somente após configuração</strong></div></div></section><section className="panel"><div className="section-head" style={{marginBottom:4}}><div><div className="eyebrow">Atalhos</div><h2 style={{marginTop:8}}>O que você quer consultar?</h2></div></div><div className="table-tools"><button className="btn btn-outline btn-small" onClick={()=>onSelect('Clientes')} data-testid="button-atalho-clientes"><Users size={14}/> Clientes</button><button className="btn btn-outline btn-small" onClick={()=>onSelect('MikroTik')} data-testid="button-atalho-router"><RouterIcon size={14}/> MikroTik</button><button className="btn btn-outline btn-small" onClick={()=>onSelect('Logs')} data-testid="button-atalho-logs"><ListFilter size={14}/> Logs</button></div><p style={{fontSize:10,color:'hsl(var(--muted-foreground))',marginBottom:0}}>Os indicadores usam registros persistidos no backend.</p></section></>;
}
function CustomerTools({query,setQuery,filter,setFilter}:{query:string;setQuery:(v:string)=>void;filter:string;setFilter:(v:string)=>void}) {
  return <div className="table-tools"><label className="search-box"><Search size={14}/><input value={query} onChange={e=>setQuery(e.target.value)} placeholder="Buscar cliente demo" aria-label="Buscar cliente" data-testid="input-busca-cliente"/></label>{['Todos','Ativo','Aguardando','Expirado'].map(item=><button key={item} className={`filter-btn ${filter===item?'active':''}`} onClick={()=>setFilter(item)} data-testid={`filter-cliente-${item.toLowerCase()}`}>{item}</button>)}</div>;
}
function CustomerTable({rows}:{rows:typeof customers}) {
  return <div className="table-wrap" data-testid="table-clientes"><table><thead><tr><th>Cliente / usuário demo</th><th>Plano de exemplo</th><th>Situação ilustrativa</th><th>Última conexão</th></tr></thead><tbody>{rows.length ? rows.map((c,i)=><tr key={c.user} data-testid={`row-cliente-${i}`}><td><strong>{c.name}</strong><br/><span style={{color:'hsl(var(--muted-foreground))'}}>{c.user}</span></td><td>{c.plan}</td><td><span className={`status ${c.status!=='Ativo'?'pending':''}`}>{c.status}</span></td><td>{c.last}</td></tr>) : <tr><td colSpan={4}>Nenhum registro de demonstração corresponde ao filtro.</td></tr>}</tbody></table></div>;
}
function LogRows() {
  const rows=[['09:42:17','INFO','marina.demo · evento ilustrativo de login'],['09:16:03','INFO','Prévia local iniciada sem conexão externa'],['Ontem 20:31','AVISO','lucia.demo · exemplo de pagamento pendente'],['Ontem 18:04','INFO','Nenhuma alteração enviada ao RouterOS']];
  return <div style={{marginTop:15}}>{rows.map((r,i)=><div className="log-line" key={i} data-testid={`log-demo-${i}`}><span className="log-time">{r[0]}</span><span className="log-level">{r[1]}</span><span>{r[2]}</span></div>)}</div>;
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
    <div className="eyebrow">MikroTik-only · guia do operador</div><h1 style={{maxWidth:760}}>Do protótipo ao HotSpot real.</h1><p className="lede">Esta interface é uma prévia local. O RouterOS pode servir páginas estáticas do HotSpot, mas esta aplicação React não fala com roteadores, gateway PIX ou banco de clientes.</p>
    <div className="warning-panel" style={{marginTop:26}} data-testid="notice-sem-integracao"><strong>Antes de começar:</strong> nada nesta página cria usuários, ativa pagamentos ou altera um MikroTik. Planeje uma implantação separada e teste em equipamento de laboratório.</div>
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
        {['Gateway PIX: credenciais protegidas no backend, webhooks e confirmação verificável.','Cadastro de clientes: backend com autenticação, autorização e política de privacidade.','RouterOS API: serviço intermediário com acesso mínimo, rede protegida e auditoria.','Nunca coloque senha de roteador, chave PIX ou token em HTML, JavaScript ou localStorage.'].map((x,i)=><div className="check-item" key={x} data-testid={`integracao-item-${i+1}`}><LockKeyhole size={15} color="hsl(var(--primary))"/><span>{x}</span></div>)}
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
