import { useEffect, useState } from "react";
import { AlertCircle, RefreshCw } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatBeijingDateTime } from "@/lib/beijing-time";
import { fetchFuturesOverview, type FuturesOverview } from "@/lib/futures";

export function FuturesPage() {
  const [overview, setOverview] = useState<FuturesOverview | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    void loadOverview();
  }, []);

  async function loadOverview() {
    setIsLoading(true);
    setError(null);
    try {
      setOverview(await fetchFuturesOverview());
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : "读取股指期货概览失败");
    } finally {
      setIsLoading(false);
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

  if (!position) {
    return (
      <Card>
        <CardHeader><CardTitle>暂无持仓数据</CardTitle></CardHeader>
        <CardContent className="text-sm text-muted-foreground">持仓由运维初始化，页面只做只读展示。</CardContent>
      </Card>
    );
  }

  return (
    <div className="space-y-4">
      {overview?.quote_error ? (
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertTitle>期货行情不可用</AlertTitle>
          <AlertDescription>{overview.quote_error}</AlertDescription>
        </Alert>
      ) : null}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="outline">{position.contract_code}</Badge>
          <Badge variant="secondary">多 {position.lots} 手</Badge>
          <span className="text-sm text-muted-foreground">
            行情 {formatBeijingDateTime(quote?.quote_at, { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })}
          </span>
        </div>
        <Button type="button" variant="outline" size="sm" onClick={loadOverview}>
          <RefreshCw className="h-4 w-4" />
          刷新
        </Button>
      </div>

      {metrics ? (
        <>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <MetricCard label="IC 最新价" value={formatNumber(quote?.price)} suffix="点" />
            <MetricCard label="风险度" value={formatPercent(metrics.risk_degree)} detail={`阈值 ${formatPercent(metrics.risk_threshold)}`} danger={metrics.risk_degree >= metrics.risk_threshold} />
            <MetricCard label="浮动盈亏" value={formatSignedMoney(metrics.pnl)} detail={`净盈亏 ${formatSignedMoney(metrics.net_pnl)}`} positive={metrics.pnl >= 0} />
            <MetricCard label="动态权益" value={formatMoney(metrics.equity)} detail={`可用 ${formatMoney(metrics.available)}`} />
          </div>

          <Card>
            <CardHeader><CardTitle>关键数据</CardTitle></CardHeader>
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

function InfoRow({ label, value }: { label: string; value: string }) {
  return <div className="flex items-center justify-between gap-3 text-sm"><span className="text-muted-foreground">{label}</span><span className="font-medium tabular-nums">{value}</span></div>;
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
