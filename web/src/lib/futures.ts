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
  quote?: FuturesQuote;
  spot?: FuturesQuote;
  spot_error?: string;
  quote_error?: string;
  metrics?: FuturesMetrics;
};

/** fetchFuturesOverview 读取持仓、IC 行情、中证500和风险指标。 */
export function fetchFuturesOverview() {
  return requestJSON<FuturesOverview>("/api/v1/finance/futures/overview", {}, "读取股指期货概览失败");
}
