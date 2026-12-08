import { Fragment, useEffect, useState } from "react";
import { AlertCircle, RefreshCw } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatBeijingDate } from "@/lib/beijing-time";
import {
  fetchFuturesRolls,
  fetchFuturesSnapshots,
  refreshFuturesOverview,
  type FuturesOverview,
  type FuturesPosition,
  type FuturesRoll,
  type FuturesSnapshot,
  type FuturesSnapshotPage,
} from "@/lib/futures";

const PAGE_SIZE = 5;

export function FuturesPage() {
  const [overview, setOverview] = useState<FuturesOverview | null>(null);
  const [riskData, setRiskData] = useState<FuturesSnapshotPage | null>(null);
  const [rolls, setRolls] = useState<FuturesRoll[]>([]);
  const [riskPage, setRiskPage] = useState(1);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    void loadAll();
  }, []);

  async function loadAll() {
    setIsLoading(true);
    setError(null);
    try {
      setOverview(await refreshFuturesOverview());
      const [risk, rollRows] = await Promise.all([
        fetchFuturesSnapshots(1, PAGE_SIZE),
        fetchFuturesRolls(),
      ]);
      setRiskData(risk);
      setRolls(rollRows);
      setRiskPage(1);
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : "读取股指期货数据失败");
    } finally {
      setIsLoading(false);
    }
  }

  async function changeRiskPage(page: number) {
    setRiskPage(page);
    try {
      const data = await fetchFuturesSnapshots(page, PAGE_SIZE);
      setRiskData(data);
    } catch (pageError) {
      setError(pageError instanceof Error ? pageError.message : "读取风险快照失败");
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

      <div className="flex justify-end">
        <Button type="button" variant="outline" size="sm" onClick={loadAll}>
          <RefreshCw className="h-4 w-4" />
          刷新
        </Button>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>收益统计</CardTitle>
          <CardDescription>当前持仓累计盈亏和年化。</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-x-8 gap-y-3 sm:grid-cols-2 xl:grid-cols-4">
          <InfoRow label="初始资金" value={position.initial_equity > 0 ? formatMoney(position.initial_equity) : "-"} />
          <InfoRow label="当前权益" value={metrics ? formatMoney(metrics.equity) : "-"} />
          <InfoRow label="累计净盈亏" value={metrics ? formatSignedMoney(metrics.net_pnl) : "-"} valueClassName={metrics ? valueClass(metrics.net_pnl) : ""} />
          <InfoRow label="累计收益率（本金）" value={metrics ? formatPercent(metrics.cumulative_return_on_initial) : "-"} valueClassName={metrics ? valueClass(metrics.cumulative_return_on_initial) : ""} />
          <InfoRow label="保证金收益率" value={metrics ? formatPercent(metrics.return_on_margin) : "-"} valueClassName={metrics ? valueClass(metrics.return_on_margin) : ""} />
          <InfoRow label="年化本金收益率" value={metrics ? formatPercent(metrics.annualized_return_on_initial) : "-"} valueClassName={metrics ? valueClass(metrics.annualized_return_on_initial) : ""} />
          <InfoRow label="年化保证金收益率" value={metrics ? formatPercent(metrics.annualized_return) : "-"} valueClassName={metrics ? valueClass(metrics.annualized_return) : ""} />
          <InfoRow label="手续费合计" value={formatMoney(position.fees)} />
          <InfoRow label="手续费/初始资金" value={metrics ? formatPercent4(metrics.fee_to_initial) : "-"} />
          <InfoRow label="手续费/保证金" value={metrics ? formatPercent4(metrics.fee_to_margin) : "-"} />
          <InfoRow label="持有天数" value={metrics ? `${metrics.holding_days} 天` : "-"} />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>期货账户</CardTitle>
          <CardDescription>账户和合约的基础参数。</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-x-8 gap-y-3 sm:grid-cols-3">
          <InfoRow label="期货公司" value={overview?.broker_name || "-"} />
          <InfoRow label="保证金率" value={formatPercent(position.margin_rate)} />
          <InfoRow label="手续费率" value={formatFeeModel(overview?.fee_fixed)} />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>风险监控</CardTitle>
          <CardDescription>按交易日记录；收盘风险度用收盘价和上一结算价，结算风险度用当日结算价。阈值 {formatPercent(position.risk_threshold)}。</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>日期</TableHead>
                <TableHead className="text-right">开仓均价</TableHead>
                <TableHead className="text-right">保证金基准价</TableHead>
                <TableHead className="text-right">IC 结算价</TableHead>
                <TableHead className="text-right">收盘风险度</TableHead>
                <TableHead className="text-right">结算风险度</TableHead>
                <TableHead className="text-right">结算保证金</TableHead>
                <TableHead className="text-right">结算权益</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {riskData?.items.length ? riskData.items.map((item) => (
                <Fragment key={item.id}>
                  <TableRow>
                    <TableCell>{formatBeijingDate(item.trade_date)}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatNumber(position.entry_price)}</TableCell>
                    <TableCell className="text-right tabular-nums">{item.margin_price > 0 ? formatNumber(item.margin_price) : "-"}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatNumber(item.price)}</TableCell>
                    <TableCell className={`text-right tabular-nums ${item.close_risk_degree > 0 ? (item.close_risk_degree >= position.risk_threshold ? "text-red-600" : "text-emerald-600") : "text-muted-foreground"}`}>{item.close_risk_degree > 0 ? formatPercent(item.close_risk_degree) : "-"}</TableCell>
                    <TableCell className={`text-right tabular-nums ${item.risk_degree >= position.risk_threshold ? "text-red-600" : "text-emerald-600"}`}>{formatPercent(item.risk_degree)}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatMoney(item.margin)}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatMoney(item.equity)}</TableCell>
                  </TableRow>
                  <TableRow>
                    <TableCell colSpan={8} className="border-t-0 py-1 text-xs text-muted-foreground whitespace-pre-line">
                      {riskFormula(position, item, metrics?.multiplier ?? 200)}
                    </TableCell>
                  </TableRow>
                </Fragment>
              )) : <EmptyRow colSpan={8} />}
            </TableBody>
          </Table>
          <TablePager page={riskPage} total={riskData?.total ?? 0} onChange={changeRiskPage} />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>移仓计划</CardTitle>
          <CardDescription>当前合约的未来计划和历史移仓记录。</CardDescription>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>状态</TableHead>
                <TableHead className="text-right">手数</TableHead>
                <TableHead>合约</TableHead>
                <TableHead>计划/执行日</TableHead>
                <TableHead className="text-right">从价</TableHead>
                <TableHead className="text-right">到价</TableHead>
                <TableHead className="text-right">价差</TableHead>
                <TableHead className="text-right">手续费</TableHead>
                <TableHead className="text-right">期初权益</TableHead>
                <TableHead className="text-right">期末权益</TableHead>
                <TableHead className="text-right">盈亏</TableHead>
                <TableHead className="text-right">收益率</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rolls.length ? rolls.map((item, index) => (
                <Fragment key={`${item.id}-${index}`}>
                  <TableRow>
                    <TableCell><Badge variant={item.status === "planned" ? "secondary" : "outline"}>{rollStatusLabel(item.status)}</Badge></TableCell>
                    <TableCell className="text-right tabular-nums">{item.lots} 手</TableCell>
                    <TableCell>{rollContract(item)}</TableCell>
                    <TableCell>{formatBeijingDate(item.executed_date || item.planned_date)}</TableCell>
                    <TableCell className="text-right tabular-nums">{item.from_price ? formatNumber(item.from_price) : "-"}</TableCell>
                    <TableCell className="text-right tabular-nums">{item.to_price ? formatNumber(item.to_price) : "-"}</TableCell>
                    <TableCell className={`text-right tabular-nums ${item.spread ? valueClass(item.spread) : ""}`}>{item.spread ? formatSignedNumber(item.spread) : "-"}</TableCell>
                    <TableCell className="text-right tabular-nums">{item.fees ? formatMoney(item.fees) : "-"}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatMoney(item.opening_equity)}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatMoney(item.closing_equity)}</TableCell>
                    <TableCell className={`text-right tabular-nums ${item.pnl ? valueClass(item.pnl) : ""}`}>{item.pnl ? formatSignedMoney(item.pnl) : "-"}</TableCell>
                    <TableCell className={`text-right tabular-nums ${item.return_on_margin ? valueClass(item.return_on_margin) : ""}`}>{item.return_on_margin ? formatPercent(item.return_on_margin) : "-"}</TableCell>
                  </TableRow>
                  <TableRow>
                    <TableCell colSpan={12} className="border-t-0 py-1 text-xs text-muted-foreground">
                      {rollFormula(item, metrics?.multiplier ?? 200)}
                    </TableCell>
                  </TableRow>
                </Fragment>
              )) : <EmptyRow colSpan={12} />}
            </TableBody>
          </Table>
        </CardContent>
      </Card>

    </div>
  );
}

function TablePager({ page, total, onChange }: { page: number; total: number; onChange: (page: number) => void }) {
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  return (
    <div className="flex items-center justify-end gap-3 text-sm">
      <Button type="button" variant="outline" size="sm" disabled={page <= 1} onClick={() => onChange(page - 1)}>上一页</Button>
      <span className="text-muted-foreground">第 {page} / {pages} 页</span>
      <Button type="button" variant="outline" size="sm" disabled={page >= pages} onClick={() => onChange(page + 1)}>下一页</Button>
    </div>
  );
}

function EmptyRow({ colSpan }: { colSpan: number }) {
  return <TableRow><TableCell colSpan={colSpan} className="py-8 text-center text-muted-foreground">暂无数据</TableCell></TableRow>;
}

function InfoRow({ label, value, valueClassName }: { label: string; value: string; valueClassName?: string }) {
  return <div className="flex items-center justify-between gap-3 text-sm"><span className="text-muted-foreground">{label}</span><span className={`font-medium tabular-nums ${valueClassName ?? ""}`}>{value}</span></div>;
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

function formatPercent4(value?: number) {
  return `${((value ?? 0) * 100).toFixed(4)}%`;
}

function formatFeeModel(fixed?: number) {
  const exchange = "交易所 0.0023%";
  if (!fixed || fixed <= 0) {
    return `${exchange} + 期货公司固定 IC 待确认`;
  }
  return `${exchange} + 期货公司固定 IC ${formatMoney(fixed)} 元（待确认）`;
}

function valueClass(value: number) {
  if (value > 0) return "text-red-600";
  if (value < 0) return "text-emerald-600";
  return "";
}

function rollContract(item: FuturesRoll) {
  if (item.status === "holding") return `${item.to_contract}（持有）`;
  return `${item.from_contract || "-"} → ${item.to_contract}`;
}

function rollStatusLabel(status: string) {
  if (status === "planned") return "计划";
  if (status === "open") return "开仓";
  if (status === "holding") return "持有";
  if (status === "done") return "已执行";
  return status;
}

function riskFormula(position: FuturesPosition, item: FuturesSnapshot, multiplier: number) {
  const settlement = riskFormulaPart(position, multiplier, item.price, item.margin_price, item.margin, item.equity, item.risk_degree);
  if (item.close_price > 0 && item.close_margin_price > 0) {
    const close = riskFormulaPart(position, multiplier, item.close_price, item.close_margin_price, item.close_margin, item.close_equity, item.close_risk_degree);
    return `收盘：${close}\n结算：${settlement}`;
  }
  return `结算：${settlement}`;
}

function riskFormulaPart(
  position: FuturesPosition,
  multiplier: number,
  price: number,
  marginBasis: number,
  margin: number,
  equity: number,
  riskDegree: number,
) {
  const marginPart = marginBasis > 0
    ? `IC ${formatNumber(price)}；持仓保证金 = ${formatNumber(marginBasis)} × ${formatNumber(multiplier)} × ${position.lots} × ${formatPercent(position.margin_rate)} = ${formatMoney(margin)}`
    : `持仓保证金 = ${formatMoney(margin)}`;
  return `${marginPart}；风险度 = ${formatMoney(margin)} ÷ ${formatMoney(equity)} = ${formatPercent(riskDegree)}`;
}

function rollFormula(item: FuturesRoll, multiplier: number) {
  if (item.status === "open") {
    return `初始开仓：${formatMoney(item.opening_equity)} − (${formatMoney(item.exchange_fee)} + ${formatMoney(item.fixed_fee)}) = ${formatMoney(item.closing_equity)}`;
  }
  if (item.status === "holding") {
    return `最新收盘：${formatMoney(item.opening_equity)} + (${formatNumber(item.to_price)} − ${formatNumber(item.from_price)}) × ${formatNumber(multiplier)} = ${formatMoney(item.closing_equity)}`;
  }
  if (item.status === "planned") {
    return `计划移仓：${formatMoney(item.opening_equity)} − (${formatMoney(item.exchange_fee)} + ${formatMoney(item.fixed_fee)}) = ${formatMoney(item.closing_equity)}（估算）`;
  }
  return `${rollStatusLabel(item.status)}：${formatMoney(item.opening_equity)} − ${formatMoney(item.fees)} = ${formatMoney(item.closing_equity)}${item.note ? `；${item.note}` : ""}`;
}
