import { FormattedNumberInput } from "../layout/FormattedNumberInput";
import { formatAmount } from "../../utils/numberFormat";
import "./EnrollmentPaymentFields.css";
import { useEffect, useState } from "react";
import { InlineNotification, Select, SelectItem, TextInput } from "@carbon/react";
import { getEnrollmentPremium } from "../../api/resources";

function localNow() {
  const now = new Date();
  return new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

export function enrollmentPayment(data: FormData) {
  const value = (key: string) => String(data.get(`payment_${key}`) ?? "").trim();
  const status = value("status");
  if (!["PAID", "PARTIALLY_PAID", "WAIVED", "UNPAID"].includes(status)) throw new Error("Select a payment status.");
  const total = value("total");
  const amount = status === "PAID" ? total : status === "PARTIALLY_PAID" ? value("amount") : "0";
  if (!/^\d{1,12}(\.\d{1,2})?$/.test(total)) throw new Error("Enter a valid total payable with at most two decimal places.");
  if (Number(amount) > Number(total)) throw new Error("Payment amount cannot exceed total payable.");
  const dependants = Number(value("dependants"));
  if (!Number.isInteger(dependants) || dependants < 0) throw new Error("Enter a non-negative whole number of dependants.");
  if (!/^\d{1,12}(\.\d{1,2})?$/.test(amount)) throw new Error("Enter a valid payment amount with at most two decimal places.");
  if ((status === "PAID" || status === "UNPAID") && Number(total) === 0) throw new Error("Enter a total payable greater than zero for this status.");
  if (status === "PARTIALLY_PAID" && (Number(amount) <= 0 || Number(amount) >= Number(total))) throw new Error("Enter a partial payment greater than zero and less than the total payable.");
  if (status === "WAIVED" && !value("waiver_reason")) throw new Error("Give the reason the premium is waived.");
  return { payment_status: status, ...(status === "WAIVED" ? { waiver_reason: value("waiver_reason") } : {}), total_amount_payable: total, dependants_covered: dependants, receipt_number: value("receipt"), payment_reference: value("reference"), payment_date: value("date"), payment_amount: amount, payment_method: value("method"), paid_by: value("payer") };
}

export function EnrollmentPaymentFields({ policyID, payer = "" }: { policyID: string; payer?: string }) {
  const [dependants, setDependants] = useState("0");
  const [total, setTotal] = useState("");
  const [status, setStatus] = useState("");
  const [amount, setAmount] = useState("");
  const [premium, setPremium] = useState<number | undefined>();
  const [error, setError] = useState("");
  useEffect(() => {
    let cancelled = false;
    setStatus(""); setAmount(""); setPremium(undefined); setDependants("0"); setTotal(""); setError("");
    if (policyID) getEnrollmentPremium(Number(policyID)).then((item) => {
      if (cancelled) return;
      const price = item.premiums[0]?.premium_amount;
      if (price === undefined) { setError("This package has no active premium."); return; }
      setPremium(Number(price));
    }).catch((cause: Error) => { if (!cancelled) setError(cause.message); });
    return () => { cancelled = true; };
  }, [policyID]);
  const recordsPayment = status === "PAID" || status === "PARTIALLY_PAID";
  const dependantCount = Number(dependants);
  const dependantError = dependants !== "" && (!Number.isInteger(dependantCount) || dependantCount < 0)
    ? "Enter a non-negative whole number of dependants."
    : "";
  return <div style={{ gridColumn: "1 / -1" }}>
    {error && <InlineNotification kind="error" title="Could not load premium" subtitle={error} hideCloseButton />}
    <div className="member-section-grid enrollment-payment-grid">
      <FormattedNumberInput size="sm" id="payment-dependants" name="payment_dependants" labelText="Number of dependants to cover" decimals={0} maxDigits={10} maxValue={2147483647} invalid={Boolean(dependantError)} invalidText={dependantError} value={dependants} onValueChange={setDependants} helperText="Enter 0 for individual coverage." required />
      <FormattedNumberInput size="sm" id="payment-total-premium" name="payment_total" labelText="Total payable (UGX)" maxDigits={12} value={total} onValueChange={setTotal} helperText="Enter the agreed total premium payable." required />
      <Select size="sm" id="payment-status" name="payment_status" labelText="Payment status" value={status} onChange={(event) => setStatus(event.target.value)} required>
        <SelectItem value="" text="Select payment status" />
        <SelectItem value="PAID" text="Full payment" />
        <SelectItem value="PARTIALLY_PAID" text="Partial payment" />
        <SelectItem value="WAIVED" text="Waived" />
        <SelectItem value="UNPAID" text="Unpaid" />
      </Select>
      {status === "WAIVED" && <TextInput size="sm" id="payment-waiver-reason" name="payment_waiver_reason" labelText="Reason for the waiver" helperText="Needs the Waive Premium privilege. Kept on the invoice." maxLength={500} required />}
      {recordsPayment && <>
        <Select size="sm" id="payment-method" name="payment_method" labelText="Payment method" defaultValue="" required>
          <SelectItem value="" text="Select payment method" /><SelectItem value="CASH" text="Cash" /><SelectItem value="MOBILE_MONEY" text="Mobile money" /><SelectItem value="BANK_TRANSFER" text="Bank transfer" /><SelectItem value="CARD" text="Card" /><SelectItem value="CHEQUE" text="Cheque" />
        </Select>
        <TextInput size="sm" id="payment-receipt" name="payment_receipt" labelText="Receipt number" maxLength={255} required />
        <TextInput size="sm" id="payment-reference" name="payment_reference" labelText="Payment reference (optional)" maxLength={255} />
        <TextInput size="sm" id="payment-date" name="payment_date" labelText="Payment date" type="datetime-local" defaultValue={localNow()} required />
        <FormattedNumberInput size="sm" id="payment-amount" name="payment_amount" labelText="Payment amount (UGX)" maxDigits={12} maxValue={total === "" ? undefined : Number(total)} value={status === "PAID" ? total : amount} readOnly={status === "PAID"} onValueChange={setAmount} helperText={premium === undefined ? "Select a package to load its premium." : `Base premium: UGX ${formatAmount(premium)}.`} required />
        <TextInput size="sm" id="payment-payer" name="payment_payer" labelText="Paid by" defaultValue={payer} maxLength={255} required />
      </>}
    </div>
  </div>;
}
