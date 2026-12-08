import { requestJSON } from "@/lib/request";

export type FuturesQuote = {
  code: string;
  name: string;
  price: number;
  prev_close: number;
  change: number;
  pct_change: number;
  quote_at: string;
  source: string;
};

export type FuturesPosition = {
  id: number;
  contract_code: string;
  lots: number;
  entry_price: number;
  entry_at: string;
  account_equity: number;
  initial_equity: number;
  equity_price: number;
  equity_at: string;
  margin_rate: number;
  fees: number;
  risk_threshold: number;
  rollover_trading_days: number;
  created_at?: string;
  updated_at?: string;
};

export type FuturesMetrics = {
  multiplier: number;
  notional: number;
  margin_price: number;
  margin: number;
  equity: number;
  available: number;
  risk_degree: number;
  risk_threshold: number;
  risk_threshold_price: number;
  liquidation_price: number;
  pnl: number;
  net_pnl: number;
  return_on_margin: number;
  fee_rate: number;
  fee_multiple: number;
  fee_fixed: number;
  annualized_return: number;
  cumulative_return_on_initial: number;
  annualized_return_on_initial: number;
  fee_to_initial: number;
  fee_to_margin: number;
  holding_days: number;
  expiry_date: string;
  days_to_expiry: number;
  trading_days_to_expiry: number;
  basis: number;
  basis_rate: number;
  annualized_discount: number;
};

export type FuturesOverview = {
  position?: FuturesPosition;
  broker_name?: string;
  fee_rate: number;
  fee_multiple: number;
  fee_fixed: number;
  quote?: FuturesQuote;
  spot?: FuturesQuote;
  spot_error?: string;
  quote_error?: string;
  metrics?: FuturesMetrics;
};

export type FuturesSnapshot = {
  id: number;
  trade_date: string;
  contract_code: string;
  price: number;
  close_price: number;
  spot: number;
  basis: number;
  annualized_discount: number;
  margin_price: number;
  close_margin_price: number;
  margin: number;
  close_margin: number;
  equity: number;
  close_equity: number;
  available: number;
  risk_degree: number;
  close_risk_degree: number;
  pnl: number;
  net_pnl: number;
  return_on_margin: number;
  holding_days: number;
  trading_days_to_expiry: number;
};

export type FuturesSnapshotPage = {
  items: FuturesSnapshot[];
  total: number;
  page: number;
  page_size: number;
};

export type FuturesRoll = {
  id: number;
  lots: number;
  from_contract: string;
  to_contract: string;
  planned_date?: string;
  executed_date?: string;
  from_price: number;
  to_price: number;
  spread: number;
  fees: number;
  exchange_fee: number;
  fixed_fee: number;
  opening_equity: number;
  closing_equity: number;
  price_change: number;
  equity: number;
  pnl: number;
  net_pnl: number;
  return_on_margin: number;
  status: string;
  note?: string;
};

/** fetchFuturesOverview 读取持仓、IC 行情、中证500和风险指标。 */
export function fetchFuturesOverview() {
  return requestJSON<FuturesOverview>("/api/v1/finance/futures/overview", {}, "读取股指期货概览失败");
}

/** refreshFuturesOverview 刷新行情并保存当日快照。 */
export function refreshFuturesOverview() {
  return requestJSON<FuturesOverview>("/api/v1/finance/futures/refresh", { method: "POST" }, "刷新股指期货行情失败");
}

/** fetchFuturesSnapshots 读取每日风险/收益快照分页。 */
export function fetchFuturesSnapshots(page: number, pageSize = 5) {
  return requestJSON<FuturesSnapshotPage>(
    `/api/v1/finance/futures/snapshots?page=${page}&page_size=${pageSize}`,
    {},
    "读取期货每日快照失败",
  );
}

/** fetchFuturesRolls 读取历史移仓和未来移仓计划。 */
export function fetchFuturesRolls() {
  return requestJSON<FuturesRoll[]>("/api/v1/finance/futures/rolls", {}, "读取期货移仓计划失败");
}
