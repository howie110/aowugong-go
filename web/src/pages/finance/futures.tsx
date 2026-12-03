import { useEffect, useState } from "react";
import { AlertCircle, RefreshCw } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatBeijingDate, formatBeijingDateTime } from "@/lib/beijing-time";
import {
  fetchFuturesRolls,
  fetchFuturesSnapshots,
  refreshFuturesOverview,
  type FuturesOverview,
  type FuturesRoll,
  type FuturesSnapshotPage,
} from "@/lib/futures";

const PAGE_SIZE = 5;

export function FuturesPage() {
  const [overview, setOverview] = useState<FuturesOverview | null>(null);
  const [riskData, setRiskData] = useState<FuturesSnapshotPage | null>(null);
  const [profitData, setProfitData] = useState<FuturesSnapshotPage | null>(null);
  const [rolls, setRolls] = useState<FuturesRoll[]>([]);
  const [riskPage, setRiskPage] = useState(1);
  const [profitPage, setProfitPage] = useState(1);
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
      const [risk, profit, rollRows] = await Promise.all([
        fetchFuturesSnapshots(1, PAGE_SIZE),
        fetchFuturesSnapshots(1, PAGE_SIZE),
        fetchFuturesRolls(),
      ]);
      setRiskData(risk);
      setProfitData(profit);
      setRolls(rollRows);
      setRiskPage(1);
      setProfitPage(1);
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : "读取股指期货数据失败");
    } finally {
      setIsLoading(false);
    }
  }

  async function changeRiskPage(page: number) {
    setRiskPage(page);
    try {
      setRiskData(await fetchFuturesSnapshots(page, PAGE_SIZE));
    } catch (pageError) {
      setError(pageError instanceof Error ? pageError.message : "读取风险快照失败");
    }
  }

  async function changeProfitPage(page: number) {
    setProfitPage(page);
    try {
      setProfitData(await fetchFuturesSnapshots(page, PAGE_SIZE));
    } catch (pageError) {
      setError(pageError instanceof Error ? pageError.message : "读取收益快照失败");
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
        <Button type="button" variant="outline" size="sm" onClick={loadAll}>
          <RefreshCw className="h-4 w-4" />
          刷新
        </Button>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>主信息</CardTitle>
          <CardDescription>账户和合约的基础参数。</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-x-8 gap-y-3 sm:grid-cols-2 xl:grid-cols-4">
          <InfoRow label="期货公司" value={overview?.broker_name || "-"} />
          <InfoRow label="合约" value={position.contract_code} />
          <InfoRow label="手数" value={`${position.lots} 手`} />
          <InfoRow label="开仓价" value={`${formatNumber(position.entry_price)} 点`} />
          <InfoRow label="开仓时间" value={formatBeijingDateTime(position.entry_at, { year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })} />
          <InfoRow label="账户权益" value={formatMoney(position.account_equity)} />
          <InfoRow label="保证金率" value={formatPercent(position.margin_rate)} />
          <InfoRow label="手续费" value={`${formatMoney(position.fees / Math.max(position.lots, 1))} 元/手`} />
          <InfoRow label="风险阈值" value={formatPercent(position.risk_threshold)} />
          <InfoRow label="移仓准备" value={`${position.rollover_trading_days} 个交易日`} />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>风险监控</CardTitle>
          <CardDescription>按交易日记录；风险度阈值 {formatPercent(position.risk_threshold)}。</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>日期</TableHead>
                <TableHead className="text-right">IC 收盘</TableHead>
                <TableHead className="text-right">中证500</TableHead>
                <TableHead className="text-right">基差</TableHead>
                <TableHead className="text-right">风险度</TableHead>
                <TableHead className="text-right">保证金</TableHead>
                <TableHead className="text-right">动态权益</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {riskData?.items.length ? riskData.items.map((item) => (
                <TableRow key={item.id}>
                  <TableCell>{formatBeijingDate(item.trade_date)}</TableCell>
                  <TableCell className="text-right tabular-nums">{formatNumber(item.price)}</TableCell>
                  <TableCell className="text-right tabular-nums">{item.spot > 0 ? formatNumber(item.spot) : "-"}</TableCell>
                  <TableCell className="text-right tabular-nums">{formatSignedNumber(item.basis)}</TableCell>
                  <TableCell className={`text-right tabular-nums ${item.risk_degree >= position.risk_threshold ? "text-destructive" : ""}`}>{formatPercent(item.risk_degree)}</TableCell>
                  <TableCell className="text-right tabular-nums">{formatMoney(item.margin)}</TableCell>
                  <TableCell className="text-right tabular-nums">{formatMoney(item.equity)}</TableCell>
                </TableRow>
              )) : <EmptyRow colSpan={7} />}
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
                <TableHead>从</TableHead>
                <TableHead>到</TableHead>
                <TableHead>计划/执行日</TableHead>
                <TableHead className="text-right">价差</TableHead>
                <TableHead className="text-right">手续费</TableHead>
                <TableHead>备注</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rolls.length ? rolls.map((item, index) => (
                <TableRow key={`${item.id}-${index}`}>
                  <TableCell><Badge variant={item.status === "planned" ? "secondary" : "outline"}>{item.status === "planned" ? "计划" : "已执行"}</Badge></TableCell>
                  <TableCell>{item.from_contract}</TableCell>
                  <TableCell>{item.to_contract}</TableCell>
                  <TableCell>{formatBeijingDate(item.executed_date || item.planned_date)}</TableCell>
                  <TableCell className="text-right tabular-nums">{item.spread ? formatSignedNumber(item.spread) : "-"}</TableCell>
                  <TableCell className="text-right tabular-nums">{item.fees ? formatMoney(item.fees) : "-"}</TableCell>
                  <TableCell className="text-muted-foreground">{item.note || "-"}</TableCell>
                </TableRow>
              )) : <EmptyRow colSpan={7} />}
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>收益统计</CardTitle>
          <CardDescription>按交易日记录浮动盈亏和保证金收益率。</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>日期</TableHead>
                <TableHead className="text-right">浮动盈亏</TableHead>
                <TableHead className="text-right">净盈亏</TableHead>
                <TableHead className="text-right">保证金收益率</TableHead>
                <TableHead className="text-right">动态权益</TableHead>
                <TableHead className="text-right">持有天数</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {profitData?.items.length ? profitData.items.map((item) => (
                <TableRow key={item.id}>
                  <TableCell>{formatBeijingDate(item.trade_date)}</TableCell>
                  <TableCell className={`text-right tabular-nums ${item.pnl >= 0 ? "text-red-600" : "text-emerald-600"}`}>{formatSignedMoney(item.pnl)}</TableCell>
                  <TableCell className={`text-right tabular-nums ${item.net_pnl >= 0 ? "text-red-600" : "text-emerald-600"}`}>{formatSignedMoney(item.net_pnl)}</TableCell>
                  <TableCell className="text-right tabular-nums">{formatPercent(item.return_on_margin)}</TableCell>
                  <TableCell className="text-right tabular-nums">{formatMoney(item.equity)}</TableCell>
                  <TableCell className="text-right tabular-nums">{item.holding_days} 天</TableCell>
                </TableRow>
              )) : <EmptyRow colSpan={6} />}
            </TableBody>
          </Table>
          <TablePager page={profitPage} total={profitData?.total ?? 0} onChange={changeProfitPage} />
        </CardContent>
      </Card>

      {overview?.spot_error ? (
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertTitle>中证500行情不可用</AlertTitle>
          <AlertDescription>{overview.spot_error}</AlertDescription>
        </Alert>
      ) : null}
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
