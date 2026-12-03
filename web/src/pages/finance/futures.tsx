import { useEffect, useState, type Dispatch, type ReactNode, type SetStateAction } from "react";
import { AlertCircle, Pencil, RefreshCw, Save, X } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Spinner } from "@/components/ui/spinner";
import { formatBeijingDateTime, formatBeijingInputDateTime } from "@/lib/beijing-time";
import {
  fetchFuturesOverview,
  saveFuturesPosition,
  type FuturesOverview,
  type FuturesPositionInput,
} from "@/lib/futures";
import { notify } from "@/lib/notify";

type FormState = {
  contract_code: string;
  lots: string;
  entry_price: string;
  entry_at: string;
  account_equity: string;
  equity_price: string;
  equity_at: string;
  margin_rate_percent: string;
  fees: string;
  risk_threshold_percent: string;
  rollover_trading_days: string;
};

const defaultForm = (): FormState => ({
  contract_code: "IC2703",
  lots: "1",
  entry_price: "6349.8",
  entry_at: "2026-12-01T10:38",
  account_equity: "507263",
  equity_price: "6382.2",
  equity_at: formatBeijingInputDateTime(new Date()),
  margin_rate_percent: "15",
  fees: "31.84",
  risk_threshold_percent: "60",
  rollover_trading_days: "10",
});

export function FuturesPage() {
  const [overview, setOverview] = useState<FuturesOverview | null>(null);
  const [form, setForm] = useState<FormState>(defaultForm);
  const [isLoading, setIsLoading] = useState(true);
  const [isSaving, setIsSaving] = useState(false);
  const [isEditing, setIsEditing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    void loadOverview();
  }, []);

  async function loadOverview() {
    setIsLoading(true);
    setError(null);
    try {
      const data = await fetchFuturesOverview();
      setOverview(data);
      if (data.position) {
        setForm(formFromPosition(data.position));
        setIsEditing(false);
      } else {
        setIsEditing(true);
      }
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : "读取股指期货概览失败");
    } finally {
      setIsLoading(false);
    }
  }

  async function handleSave() {
    let input: FuturesPositionInput;
    try {
      input = inputFromForm(form);
    } catch (validationError) {
      notify.warning(validationError instanceof Error ? validationError.message : "请检查输入");
      return;
    }
    setIsSaving(true);
    try {
      const data = await saveFuturesPosition(input);
      setOverview(data);
      setForm(formFromPosition(data.position ?? inputToPosition(input)));
      setIsEditing(false);
      notify.success("持仓已保存");
    } catch (saveError) {
      notify.errorFrom(saveError, "保存股指期货持仓失败");
    } finally {
      setIsSaving(false);
    }
  }

  if (isLoading) {
    return <Card><CardContent className="p-6 text-sm text-muted-foreground">正在读取股指期货行情...</CardContent></Card>;
  }

  if (error) {
    return (
      <Alert variant="destructive">
        <AlertCircle className="h-4 w-4" />
        <AlertTitle>读取失败</AlertTitle>
        <AlertDescription>{error}</AlertDescription>
      </Alert>
    );
  }

  const position = overview?.position;
  const metrics = overview?.metrics;
  const quote = overview?.quote;

  return (
    <div className="space-y-4">
      {overview?.quote_error ? (
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertTitle>期货行情不可用</AlertTitle>
          <AlertDescription>{overview.quote_error}</AlertDescription>
        </Alert>
      ) : null}

      {position ? (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant="outline">{position.contract_code}</Badge>
            <Badge variant="secondary">多 {position.lots} 手</Badge>
            <span className="text-sm text-muted-foreground">
              行情 {formatBeijingDateTime(quote?.quote_at, { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })}
            </span>
          </div>
          <div className="flex gap-2">
            <Button type="button" variant="outline" size="sm" onClick={loadOverview}>
              <RefreshCw className="h-4 w-4" />
              刷新
            </Button>
            <Button type="button" variant="outline" size="sm" onClick={() => setIsEditing((value) => !value)}>
              {isEditing ? <X className="h-4 w-4" /> : <Pencil className="h-4 w-4" />}
              {isEditing ? "收起" : "编辑持仓"}
            </Button>
          </div>
        </div>
      ) : null}

      {position && metrics ? (
        <>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <MetricCard label="IC 最新价" value={formatNumber(quote?.price)} suffix="点" />
            <MetricCard label="风险度" value={formatPercent(metrics.risk_degree)} detail={`阈值 ${formatPercent(metrics.risk_threshold)}`} danger={metrics.risk_degree >= metrics.risk_threshold} />
            <MetricCard label="浮动盈亏" value={formatSignedMoney(metrics.pnl)} detail={`净盈亏 ${formatSignedMoney(metrics.net_pnl)}`} positive={metrics.pnl >= 0} />
            <MetricCard label="动态权益" value={formatMoney(metrics.equity)} detail={`可用 ${formatMoney(metrics.available)}`} />
          </div>

          <Card>
            <CardHeader>
              <CardTitle>关键数据</CardTitle>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="grid gap-x-8 gap-y-3 sm:grid-cols-2 xl:grid-cols-4">
                <InfoRow label="持仓保证金" value={formatMoney(metrics.margin)} />
                <InfoRow label="可用资金" value={formatMoney(metrics.available)} />
                <InfoRow label="风险阈值价" value={metrics.risk_threshold_price > 0 ? `${formatNumber(metrics.risk_threshold_price)} 点` : "-"} />
                <InfoRow label="强平价估算" value={metrics.liquidation_price > 0 ? `${formatNumber(metrics.liquidation_price)} 点` : "-"} />
                <InfoRow label="基差" value={`${formatSignedNumber(metrics.basis)} 点`} />
                <InfoRow label="年化贴水" value={formatPercent(metrics.annualized_discount)} />
                <InfoRow label="持有天数" value={`${metrics.holding_days} 天`} />
                <InfoRow label="剩余交易日" value={`${metrics.trading_days_to_expiry} 天（${metrics.expiry_date}）`} />
              </div>
              <p className="text-xs text-muted-foreground">保证金按开仓价估算，强平价以券商实际规则为准。</p>
            </CardContent>
          </Card>

          {overview?.spot_error ? (
            <Alert variant="destructive">
              <AlertCircle className="h-4 w-4" />
              <AlertTitle>中证500行情不可用</AlertTitle>
              <AlertDescription>{overview.spot_error}</AlertDescription>
            </Alert>
          ) : null}
        </>
      ) : null}

      {!position || isEditing ? (
        <Card>
          <CardHeader>
            <CardTitle>{position ? "编辑持仓" : "录入持仓"}</CardTitle>
            <CardDescription>{position ? "修改后保存会立即刷新风险结果。" : "单账户、单持仓；保存后每天自动读取 IC 和中证500行情。"}</CardDescription>
          </CardHeader>
          <CardContent>
            <PositionForm form={form} setForm={setForm} onSubmit={handleSave} isSaving={isSaving} />
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}

function PositionForm({
  form,
  setForm,
  onSubmit,
  isSaving,
}: {
  form: FormState;
  setForm: Dispatch<SetStateAction<FormState>>;
  onSubmit: () => void;
  isSaving: boolean;
}) {
  function update(key: keyof FormState, value: string) {
    setForm((current) => ({ ...current, [key]: value }));
  }

  return (
    <div className="space-y-4">
      <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        <Field label="合约代码"><Input value={form.contract_code} onChange={(event) => update("contract_code", event.target.value.toUpperCase())} placeholder="IC2703" /></Field>
        <Field label="手数"><Input type="number" min="1" step="1" value={form.lots} onChange={(event) => update("lots", event.target.value)} /></Field>
        <Field label="开仓价"><Input type="number" step="0.2" value={form.entry_price} onChange={(event) => update("entry_price", event.target.value)} /></Field>
        <Field label="开仓时间"><Input type="datetime-local" value={form.entry_at} onChange={(event) => update("entry_at", event.target.value)} /></Field>
        <Field label="账户权益"><Input type="number" step="0.01" value={form.account_equity} onChange={(event) => update("account_equity", event.target.value)} /></Field>
        <Field label="权益基准 IC 价"><Input type="number" step="0.2" value={form.equity_price} onChange={(event) => update("equity_price", event.target.value)} /></Field>
        <Field label="权益记录时间"><Input type="datetime-local" value={form.equity_at} onChange={(event) => update("equity_at", event.target.value)} /></Field>
        <Field label="保证金率 %"><Input type="number" step="0.01" value={form.margin_rate_percent} onChange={(event) => update("margin_rate_percent", event.target.value)} /></Field>
        <Field label="手续费"><Input type="number" step="0.01" value={form.fees} onChange={(event) => update("fees", event.target.value)} /></Field>
        <Field label="风险度阈值 %"><Input type="number" step="0.01" value={form.risk_threshold_percent} onChange={(event) => update("risk_threshold_percent", event.target.value)} /></Field>
        <Field label="移仓准备日数"><Input type="number" min="0" step="1" value={form.rollover_trading_days} onChange={(event) => update("rollover_trading_days", event.target.value)} /></Field>
      </div>
      <div className="flex items-center gap-2">
        <Button type="button" onClick={onSubmit} disabled={isSaving}>
          {isSaving ? <Spinner /> : <Save className="h-4 w-4" />}
          保存持仓
        </Button>
        <span className="text-xs text-muted-foreground">权益基准：记录账户权益时对应的 IC 价格；出入金后更新一次即可。</span>
      </div>
    </div>
  );
}

function MetricCard({ label, value, detail, suffix, danger, positive }: { label: string; value: string; detail?: string; suffix?: string; danger?: boolean; positive?: boolean }) {
  const color = danger ? "text-destructive" : positive === true ? "text-red-600" : positive === false ? "text-emerald-600" : "";
  return (
    <Card><CardContent className="p-4">
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className={`mt-2 text-2xl font-semibold tabular-nums ${color}`}>{value}{suffix ? <span className="ml-1 text-sm font-normal text-muted-foreground">{suffix}</span> : null}</div>
      {detail ? <div className="mt-1 text-xs text-muted-foreground">{detail}</div> : null}
    </CardContent></Card>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return <div className="space-y-2"><Label>{label}</Label>{children}</div>;
}

function InfoRow({ label, value }: { label: string; value: string }) {
  return <div className="flex items-center justify-between gap-3 text-sm"><span className="text-muted-foreground">{label}</span><span className="font-medium tabular-nums">{value}</span></div>;
}

function formFromPosition(position: { contract_code: string; lots: number; entry_price: number; entry_at: string; account_equity: number; equity_price: number; equity_at: string; margin_rate: number; fees: number; risk_threshold: number; rollover_trading_days: number }): FormState {
  return {
    contract_code: position.contract_code,
    lots: String(position.lots),
    entry_price: String(position.entry_price),
    entry_at: toInputDateTime(position.entry_at),
    account_equity: String(position.account_equity),
    equity_price: String(position.equity_price),
    equity_at: toInputDateTime(position.equity_at),
    margin_rate_percent: String(position.margin_rate * 100),
    fees: String(position.fees),
    risk_threshold_percent: String(position.risk_threshold * 100),
    rollover_trading_days: String(position.rollover_trading_days),
  };
}

function inputFromForm(form: FormState): FuturesPositionInput {
  const lots = Number(form.lots);
  const entryPrice = Number(form.entry_price);
  const equity = Number(form.account_equity);
  const equityPrice = Number(form.equity_price);
  const marginRate = Number(form.margin_rate_percent) / 100;
  const riskThreshold = Number(form.risk_threshold_percent) / 100;
  const fees = Number(form.fees);
  const rollover = Number(form.rollover_trading_days);
  if (!form.contract_code.trim()) throw new Error("请填写合约代码");
  if (!Number.isFinite(lots) || lots < 1) throw new Error("手数必须大于零");
  if (!Number.isFinite(entryPrice) || entryPrice <= 0) throw new Error("开仓价必须大于零");
  if (!Number.isFinite(equity) || equity <= 0) throw new Error("账户权益必须大于零");
  if (!Number.isFinite(equityPrice) || equityPrice <= 0) throw new Error("权益基准价必须大于零");
  if (!Number.isFinite(marginRate) || marginRate <= 0 || marginRate >= 1) throw new Error("保证金率必须在 0 到 100 之间");
  if (!Number.isFinite(riskThreshold) || riskThreshold <= 0 || riskThreshold >= 1) throw new Error("风险阈值必须在 0 到 100 之间");
  if (!Number.isFinite(fees) || fees < 0) throw new Error("手续费不能为负数");
  if (!Number.isInteger(rollover) || rollover < 0) throw new Error("移仓准备日数必须是非负整数");
  return {
    contract_code: form.contract_code.trim().toUpperCase(),
    lots,
    entry_price: entryPrice,
    entry_at: form.entry_at,
    account_equity: equity,
    equity_price: equityPrice,
    equity_at: form.equity_at,
    margin_rate: marginRate,
    fees,
    risk_threshold: riskThreshold,
    rollover_trading_days: rollover,
  };
}

function inputToPosition(input: FuturesPositionInput) {
  return { ...input, id: 0, created_at: "", updated_at: "" };
}

function toInputDateTime(value: string) {
  const date = new Date(value.includes("T") ? value : value.replace(" ", "T") + "+08:00");
  return Number.isNaN(date.getTime()) ? formatBeijingInputDateTime(new Date()) : formatBeijingInputDateTime(date);
}

function formatMoney(value?: number) {
  return new Intl.NumberFormat("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(value ?? 0);
}

function formatNumber(value?: number) {
  return new Intl.NumberFormat("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(value ?? 0);
}

function formatSignedMoney(value: number) {
  return `${value >= 0 ? "+" : ""}${formatMoney(value)}`;
}

function formatSignedNumber(value: number) {
  return `${value >= 0 ? "+" : ""}${formatNumber(value)}`;
}

function formatPercent(value?: number) {
  return `${((value ?? 0) * 100).toFixed(2)}%`;
}
