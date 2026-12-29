"use client";

import Link from "next/link";
import { useAuth } from "@/components/auth/auth-provider";
import { orderService } from "@/services/order-service";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ProductImage } from "@/components/product/product-image";
import { useCartSummary } from "@/components/cart/cart-summary-provider";
import { createIdempotencyKey, PublicApiError } from "@/lib/api-contract";
import { MVP_FEATURE_GATES } from "@/lib/mvp-feature-gates";
import type {
  CheckoutRecipient,
  MvpCheckoutPaymentMethod,
  MvpCheckoutPreparation,
  MvpCheckoutQuote,
  SavedCheckoutAddress,
  ShippingAddress
} from "@/lib/checkout/types";
import { getCheckoutFormErrors, validateShippingAddress } from "@/lib/checkout/validation";
import { userErrorCodeMessage, userErrorMessage } from "@/lib/checkout/error-messages";
import { buildMvpAcceptRequest } from "@/lib/checkout/mvp";
import { clearPendingCheckout, isCheckoutOperationId, restorePendingCheckout, savePendingCheckout, type PendingCheckout } from "@/lib/checkout/pending-checkout";
import { checkoutService } from "@/services/checkout-service";
import { checkoutCampaignToken } from "@/lib/checkout/campaign";
import { LocationCombobox } from "@/components/location-combobox";
import { recordGuestOrder } from "@/lib/orders/guest-orders";

const VND = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND", maximumFractionDigits: 0 });
const EMPTY_RECIPIENT: CheckoutRecipient = { fullName: "", phone: "", email: "" };
const EMPTY_ADDRESS: ShippingAddress = { provinceCode: "", provinceName: "", wardCode: "", wardName: "", addressLine: "" };
const VOUCHER_PATTERN = /^[A-Z0-9_-]{3,50}$/u;
const REQUOTE_CODES = new Set(["QUOTE_EXPIRED", "QUOTE_NOT_FOUND", "CART_CHANGED", "CART_REPLACED", "QUOTE_INPUT_MISMATCH"]);
const REJECTED_ACCEPT_CODES = new Set(["INVALID_REQUEST", "INVALID_IDEMPOTENCY_KEY", "FEATURE_NOT_ENABLED", "GUEST_CHECKOUT_DISABLED", "GUEST_PENDING_ORDER_LIMIT"]);

function quoteDeadline(quote: MvpCheckoutQuote) {
  return Math.min(Date.parse(quote.expiresAt), Date.parse(quote.shippingExpiresAt));
}

function CheckoutSteps({ complete = false }: { complete?: boolean }) {
  return (
    <ol className="checkout-steps" aria-label="Tiến trình mua hàng">
      <li className="done"><span aria-hidden="true">✓</span><div><small>Bước 1</small><strong>Giỏ hàng</strong></div></li>
      <li className={complete ? "done" : "active"} aria-current={complete ? undefined : "step"}><span aria-hidden="true">{complete ? "✓" : "2"}</span><div><small>Bước 2</small><strong>Kiểm tra đơn hàng</strong></div></li>
      <li className={complete ? "active" : ""} aria-current={complete ? "step" : undefined}><span aria-hidden="true">3</span><div><small>Bước 3</small><strong>Đặt hàng</strong></div></li>
    </ol>
  );
}

function CheckoutLoading() {
  return <div className="checkout-loading" aria-busy="true" aria-label="Đang kiểm tra giỏ hàng"><div /><div /></div>;
}

function optionLabel(address: SavedCheckoutAddress) {
  return `${address.label} · ${address.address.addressLine}, ${address.address.wardName}`;
}

function detailsErrors(error: PublicApiError): Record<string, string> {
  const source = error.details?.errors;
  if (!Array.isArray(source)) return {};
  const fieldNames: Record<string, string> = {
    recipient_name: "fullName",
    phone: "phone",
    street: "addressLine",
    province_code: "provinceCode",
    ward_code: "wardCode",
    voucher_code: "voucherCode"
  };
  return Object.fromEntries(source.flatMap((entry) => {
    if (!entry || typeof entry !== "object") return [];
    const item = entry as Record<string, unknown>;
    return typeof item.field === "string" && typeof item.message === "string"
      ? [[fieldNames[item.field] ?? item.field, item.message]]
      : [];
  }));
}

interface CheckoutFlags {
  guestCOD?: boolean;
  guestVietQR?: boolean;
}

export function CheckoutFlow(flags: CheckoutFlags) {
  const { status, profile } = useAuth();
  const searchParams = useSearchParams();
  const mockScenario = searchParams.get("mockScenario") ?? undefined;
  const cartScenario = searchParams.get("cartScenario") ?? undefined;
  if (status !== "guest" && (status !== "authenticated" || !profile)) return <CheckoutLoading />;
  const scope = JSON.stringify([profile?.principalId ?? null, mockScenario, cartScenario]);
  return <CheckoutSession key={scope} scope={scope} guest={status === "guest"} mockScenario={mockScenario} cartScenario={cartScenario} {...flags} />;
}

function CheckoutSession({
  scope, guest, mockScenario, cartScenario, guestCOD = false, guestVietQR = false
}: CheckoutFlags & { scope: string; guest: boolean; mockScenario?: string; cartScenario?: string }) {
  const { reload: reloadCartSummary } = useCartSummary();
  const router = useRouter();
  const requestOptions = useMemo(() => ({ mockScenario, cartScenario, guest }), [mockScenario, cartScenario, guest]);
  const activeRequest = useRef<AbortController | null>(null);
  const initializedForm = useRef(false);
  const voucherInput = useRef<HTMLInputElement>(null);

  const [preparation, setPreparation] = useState<MvpCheckoutPreparation | null>(null);
  const [recipient, setRecipient] = useState<CheckoutRecipient>(EMPTY_RECIPIENT);
  const [address, setAddress] = useState<ShippingAddress>(EMPTY_ADDRESS);
  const [selectedAddressId, setSelectedAddressId] = useState("");
  const [paymentMethod, setPaymentMethod] = useState<MvpCheckoutPaymentMethod>(guest && !guestVietQR && guestCOD ? "COD" : "VIETQR");
  const [voucherCode, setVoucherCode] = useState("");
  const [quote, setQuote] = useState<MvpCheckoutQuote | null>(null);
  const [pending, setPending] = useState<PendingCheckout | null | undefined>(undefined);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pageError, setPageError] = useState("");
  const [quoteError, setQuoteError] = useState("");
  const [submitError, setSubmitError] = useState("");
  const [loading, setLoading] = useState(true);
  const [quoting, setQuoting] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [retryKey, setRetryKey] = useState(0);
  const [needsQuote, setNeedsQuote] = useState(false);

  const canUseVoucher = MVP_FEATURE_GATES.voucher
    && !guest
    && preparation?.customerMode === "REGISTERED"
    && paymentMethod === "VIETQR";
  const voucherForQuote = canUseVoucher ? voucherCode.trim().toUpperCase() : "";

  const placedOrderId = pending?.orderId;
  const placedPaymentMethod = pending?.request.payment_method;
  const destination = placedOrderId
    ? placedPaymentMethod === "VIETQR"
      ? `/payment/${encodeURIComponent(placedOrderId)}`
      : `/orders/${encodeURIComponent(placedOrderId)}/confirmation`
    : null;
  const destinationHref = destination && mockScenario
    ? `${destination}?${new URLSearchParams({ mockScenario })}`
    : destination;

  useEffect(() => {
    if (destinationHref) router.replace(destinationHref);
  }, [router, destinationHref]);

  const runCheckout = useCallback(async (attempt: PendingCheckout) => {
    if (activeRequest.current) return;
    const controller = new AbortController();
    activeRequest.current = controller;
    const options = { ...requestOptions, signal: controller.signal };

    setPending(attempt);
    setSubmitting(true);
    setSubmitError("");
    try {
      let accepted;
      if (attempt.operationId) {
        accepted = await checkoutService.getOperation(attempt.operationId, options);
      } else {
        try {
          accepted = await checkoutService.accept(attempt.request, attempt.key, options);
        } catch (cause) {
          // Order can return a failed operation with HTTP 409 on a replay.
          if (!(cause instanceof PublicApiError) || !isCheckoutOperationId(cause.operationId)) throw cause;
          const operationId = cause.operationId;
          attempt = { ...attempt, operationId };
          if (controller.signal.aborted) return;
          savePendingCheckout(attempt);
          setPending(attempt);
          accepted = await checkoutService.getOperation(operationId, options);
        }
      }
      if (controller.signal.aborted) return;
      attempt = { ...attempt, operationId: accepted.operation.operationId };
      savePendingCheckout(attempt);
      setPending(attempt);
      const result = await checkoutService.waitForOperation(accepted.operation, accepted.retryAfterSeconds, options);
      if (controller.signal.aborted) return;
      if (result.succeeded && result.orderId) {
        const placed = { ...attempt, orderId: result.orderId };
        savePendingCheckout(placed);
        setPending(placed);
        void reloadCartSummary();
      } else if (result.status === "FAILED") {
        clearPendingCheckout(attempt);
        setPending(null);
        setQuote(null);
        setNeedsQuote(true);
        setQuoteError(userErrorCodeMessage(result.errorCode, 0, "Không thể đặt đơn. Hãy báo giá lại để thử lại."));
      } else {
        setSubmitError(result.status === "MANUAL_REVIEW"
          ? "Nhân viên đang kiểm tra đơn này. Bạn có thể kiểm tra lại trạng thái đơn tại đây."
          : "Đơn vẫn đang được xử lý. Hãy kiểm tra lại trạng thái đơn.");
      }
    } catch (cause) {
      if (controller.signal.aborted) return;
      const fallback = "Chưa nhận được kết quả đặt hàng. Hãy kiểm tra lại yêu cầu này.";
      const apiError = cause instanceof PublicApiError ? cause : null;
      if (!attempt.operationId && apiError && (REQUOTE_CODES.has(apiError.code) || REJECTED_ACCEPT_CODES.has(apiError.code))) {
        clearPendingCheckout(attempt);
        setPending(null);
        setQuote(null);
        setNeedsQuote(true);
        setQuoteError(userErrorMessage(apiError, fallback));
        setFieldErrors((current) => ({ ...current, ...detailsErrors(apiError) }));
      } else {
        setSubmitError(userErrorMessage(cause, fallback));
      }
    } finally {
      if (activeRequest.current === controller) {
        activeRequest.current = null;
        setSubmitting(false);
      }
    }
  }, [reloadCartSummary, requestOptions]);

  useEffect(() => {
    let active = true;
    void Promise.resolve().then(() => {
      if (!active) return;
      const restored = restorePendingCheckout(scope);
      if (restored) void runCheckout(restored);
      else setPending(null);
    });
    return () => {
      active = false;
      activeRequest.current?.abort();
      activeRequest.current = null;
    };
  }, [runCheckout, scope]);

  const canPrepare = pending === null;
  const canLoadPreparation = pending !== undefined && (canPrepare || preparation !== null);
  useEffect(() => {
    if (!canLoadPreparation) return;
    let active = true;
    checkoutService.prepare(requestOptions).then((payload) => {
      if (!active) return;
      setPreparation(payload);
      if (initializedForm.current) return;
      initializedForm.current = true;
      const preferred = payload.savedAddresses.find((saved) => saved.isDefault) ?? payload.savedAddresses[0];
      if (preferred) {
        setSelectedAddressId(preferred.addressId);
        setRecipient(preferred.recipient);
        setAddress(preferred.address);
      } else if (payload.defaultRecipient) {
        setRecipient(payload.defaultRecipient);
      }
    }).catch((cause: unknown) => {
      if (active) setPageError(userErrorMessage(cause, "Không thể chuẩn bị Checkout lúc này."));
    }).finally(() => {
      if (active) setLoading(false);
    });
    return () => { active = false; };
  }, [canLoadPreparation, requestOptions, retryKey]);

  useEffect(() => {
    let active = true;
    let timer: ReturnType<typeof globalThis.setTimeout> | undefined;
    void Promise.resolve().then(() => {
      if (!active) return;
      if (!canPrepare || needsQuote || loading || !preparation?.items.length || validateShippingAddress(address).length > 0 || !recipient.fullName.trim() || !recipient.phone.trim()) {
        setQuoting(false);
        return;
      }
      const formatErrors = getCheckoutFormErrors(recipient, address);
      if (Object.keys(formatErrors).length > 0) {
        setFieldErrors(formatErrors);
        setQuote(null);
        setQuoting(false);
        return;
      }
      if (voucherForQuote && !VOUCHER_PATTERN.test(voucherForQuote)) {
        setQuote(null);
        setFieldErrors((current) => ({ ...current, voucherCode: "Mã ưu đãi cần từ 3 đến 50 ký tự hợp lệ." }));
        setQuoting(false);
        return;
      }
      setQuote(null);
      setQuoting(true);
      setQuoteError("");
      setFieldErrors((current) => current.voucherCode ? { ...current, voucherCode: "" } : current);
      timer = globalThis.setTimeout(() => {
        checkoutService.createQuote({
          cartRevision: preparation.cartRevision,
          paymentMethod,
          selectedAddressId: selectedAddressId || undefined,
          recipient,
          address,
          voucherCode: voucherForQuote || undefined
        }, requestOptions).then((result) => {
          if (active) setQuote(result);
        }).catch((cause: unknown) => {
          if (!active) return;
          if (cause instanceof PublicApiError && cause.code === "VOUCHER_NOT_APPLICABLE" && voucherForQuote) {
            setFieldErrors((current) => ({
              ...current,
              voucherCode: "Mã này không áp dụng cho đơn hàng. Hãy đổi hoặc xóa mã để báo giá lại."
            }));
          } else {
            setQuoteError(userErrorMessage(cause, "Chưa thể tạo Checkout quote."));
          }
        }).finally(() => {
          if (active) setQuoting(false);
        });
      }, 450);
    });
    return () => {
      active = false;
      globalThis.clearTimeout(timer);
    };
  }, [address, canPrepare, loading, needsQuote, paymentMethod, preparation, recipient, requestOptions, selectedAddressId, voucherForQuote]);

  useEffect(() => {
    if (!quote || !canPrepare) return;
    const timer = globalThis.setTimeout(() => {
      setQuote(null);
      setNeedsQuote(true);
      setQuoteError(userErrorCodeMessage("QUOTE_EXPIRED"));
    }, Math.max(0, quoteDeadline(quote) - Date.now()));
    return () => globalThis.clearTimeout(timer);
  }, [canPrepare, quote]);

  useEffect(() => {
    if (!guest || !placedOrderId || placedPaymentMethod !== "VIETQR") return;
    void orderService.detail(placedOrderId, mockScenario).then((order) => {
      recordGuestOrder({ orderId: order.orderId, orderCode: order.orderNumber, totalVnd: order.pricing.totalVnd, placedAt: order.placedAt });
    }).catch(() => { /* The payment page is still available if order detail is temporarily unavailable. */ });
  }, [guest, mockScenario, placedOrderId, placedPaymentMethod]);

  function refreshQuote() {
    setQuote(null);
    setQuoteError("");
    setPageError("");
    setLoading(true);
    setNeedsQuote(false);
    setRetryKey((value) => value + 1);
  }

  function updateVoucher(value: string) {
    const next = value.toUpperCase();
    setVoucherCode(next);
    if (next.trim() === voucherForQuote) return;
    setQuote(null);
    setQuoteError("");
    setFieldErrors((current) => ({ ...current, voucherCode: "" }));
  }

  function applySavedAddress(addressId: string) {
    setSelectedAddressId(addressId);
    const saved = preparation?.savedAddresses.find((entry) => entry.addressId === addressId);
    if (!saved) return;
    setRecipient(saved.recipient);
    setAddress(saved.address);
    setFieldErrors({});
    setQuote(null);
  }

  function updateRecipient<K extends keyof CheckoutRecipient>(key: K, value: CheckoutRecipient[K]) {
    setSelectedAddressId("");
    setRecipient((current) => ({ ...current, [key]: value }));
    setFieldErrors((current) => ({ ...current, [key]: "" }));
    setQuote(null);
  }

  function updateProvince(provinceCode: string) {
    const province = preparation?.locations.find((entry) => entry.provinceCode === provinceCode);
    setSelectedAddressId("");
    setAddress((current) => ({ ...current, provinceCode, provinceName: province?.provinceName ?? "", wardCode: "", wardName: "" }));
    setQuote(null);
  }

  function updateWard(wardCode: string) {
    const province = preparation?.locations.find((entry) => entry.provinceCode === address.provinceCode);
    const ward = province?.wards.find((entry) => entry.wardCode === wardCode);
    setSelectedAddressId("");
    setAddress((current) => ({ ...current, wardCode, wardName: ward?.wardName ?? "" }));
    setQuote(null);
  }

  function confirmCheckout() {
    if (pending !== null || activeRequest.current || !preparation || !quote || quoting) return;
    const errors = getCheckoutFormErrors(recipient, address);
    if (voucherForQuote && !VOUCHER_PATTERN.test(voucherForQuote)) errors.voucherCode = "Mã ưu đãi không hợp lệ.";
    setFieldErrors(errors);
    if (Object.keys(errors).length) return;
    if (quoteDeadline(quote) <= Date.now()) {
      setQuote(null);
      setNeedsQuote(true);
      setQuoteError(userErrorCodeMessage("QUOTE_EXPIRED"));
      return;
    }

    const attempt = { scope, key: createIdempotencyKey("checkout"), request: buildMvpAcceptRequest(quote, checkoutCampaignToken()) };
    if (!savePendingCheckout(attempt)) {
      setQuoteError("Trình duyệt chưa cho phép lưu trạng thái đặt hàng. Hãy bật bộ nhớ phiên rồi thử lại.");
      return;
    }
    void runCheckout(attempt);
  }

  if (pending === undefined) return <main className="checkout-page"><CheckoutSteps /><CheckoutLoading /></main>;
  if (destinationHref) {
    const vietQR = placedPaymentMethod === "VIETQR";
    return <main className="checkout-page"><CheckoutSteps complete /><section className="checkout-confirmed" aria-busy="true"><span className="large-spinner" aria-hidden="true" /><h1>{vietQR ? "Đang mở trang thanh toán…" : "Đang mở xác nhận đơn hàng…"}</h1><p>Nếu trang không tự chuyển, <Link href={destinationHref}>{vietQR ? "mở trang thanh toán" : "mở xác nhận đơn hàng"}</Link>.</p></section></main>;
  }
  if (pending) {
    return <main className="checkout-page"><CheckoutSteps /><section className="checkout-state-card" aria-busy={submitting}><h1>Đang theo dõi đơn đặt hàng</h1>{submitError ? <p role="alert">{submitError}</p> : <p role="status">Đang kiểm tra kết quả đặt hàng…</p>}{!submitting ? <button className="primary-button" type="button" onClick={() => void runCheckout(pending)}>Kiểm tra lại</button> : null}</section></main>;
  }
  if (guest && !guestCOD && !guestVietQR) return <main className="checkout-page"><h1>Thanh toán cho khách chưa được bật</h1><p>Bạn có thể đăng nhập để tiếp tục đặt hàng.</p><a className="primary-link" href="/login?returnUrl=%2Fcheckout">Đăng nhập</a></main>;
  if (loading) return <main className="checkout-page"><CheckoutSteps /><CheckoutLoading /></main>;
  if (pageError || !preparation) {
    return <main className="checkout-page"><CheckoutSteps /><section className="checkout-state-card error" role="alert"><span aria-hidden="true">!</span><p className="eyebrow">Cần tải lại giỏ hàng</p><h1>Chưa thể kiểm tra giỏ hàng</h1><p>{pageError || "Giỏ hàng đã thay đổi."}</p><div><button className="primary-button" type="button" onClick={refreshQuote}>Thử tải lại</button><Link className="secondary-link" href="/cart">Về giỏ hàng</Link></div></section></main>;
  }
  if (!preparation.items.length) {
    return <main className="checkout-page"><CheckoutSteps /><section className="checkout-state-card"><span className="gh-emblem" aria-hidden="true" /><p className="eyebrow">Giỏ hàng trống</p><h1>Chưa có sản phẩm để thanh toán</h1>{quoteError ? <p role="alert">{quoteError}</p> : null}<p>Hãy thêm sản phẩm vào giỏ trước khi đặt hàng.</p><Link className="primary-link" href="/products">Khám phá sản phẩm</Link></section></main>;
  }

  const selectedProvince = preparation.locations.find((entry) => entry.provinceCode === address.provinceCode);

  return (
    <main className="checkout-page">
      <CheckoutSteps />
      <div className="checkout-guest-banner"><span aria-hidden="true">♢</span><div><strong>{preparation.customerMode === "REGISTERED" ? "Bạn đang đặt hàng bằng tài khoản của mình." : "Bạn đang đặt hàng với tư cách khách."}</strong><p>Kiểm tra thông tin nhận hàng và tổng tiền trước khi đặt.</p></div></div>
      {preparation.accountDataWarning ? <div className="checkout-inline-error" role="status"><strong>Thông tin tài khoản chưa tải đầy đủ</strong><p>{preparation.accountDataWarning}</p></div> : null}

      <div className="checkout-layout">
        <div className="checkout-main-column">
          <section className="checkout-panel" aria-labelledby="recipient-title">
            <header><span>1</span><h1 id="recipient-title">Thông tin người nhận &amp; giao hàng</h1><small>Revision {preparation.cartRevision}</small></header>
            <div className="checkout-panel-body">
              {preparation.savedAddresses.length ? <label className="checkout-field full"><span>Địa chỉ đã lưu</span><select value={selectedAddressId} onChange={(event) => applySavedAddress(event.currentTarget.value)}><option value="">Nhập thông tin mới</option>{preparation.savedAddresses.map((saved) => <option value={saved.addressId} key={saved.addressId}>{optionLabel(saved)}</option>)}</select></label> : null}
              <div className="checkout-form-grid">
                <label className="checkout-field"><span>Họ và tên người nhận <b>*</b></span><input value={recipient.fullName} onChange={(event) => updateRecipient("fullName", event.currentTarget.value)} /><small className="field-error-slot" role={fieldErrors.fullName ? "alert" : undefined}>{fieldErrors.fullName ?? ""}</small></label>
                <label className="checkout-field"><span>Số điện thoại <b>*</b></span><input inputMode="tel" value={recipient.phone} onChange={(event) => updateRecipient("phone", event.currentTarget.value)} /><small className="field-error-slot" role={fieldErrors.phone ? "alert" : undefined}>{fieldErrors.phone ?? ""}</small></label>
                <label className="checkout-field full"><span>Email nhận thông báo</span><input type="email" value={recipient.email ?? ""} onChange={(event) => updateRecipient("email", event.currentTarget.value)} /><small className="field-error-slot" role={fieldErrors.email ? "alert" : undefined}>{fieldErrors.email ?? ""}</small></label>
                <label className="checkout-field"><span>Tỉnh/Thành phố <b>*</b></span><LocationCombobox ariaLabel="Tỉnh/Thành phố" placeholder="Chọn Tỉnh/Thành phố" options={preparation.locations.map((entry) => ({ value: entry.provinceCode, label: entry.provinceName }))} value={address.provinceCode} onChange={updateProvince} /><small className="field-error-slot" role={fieldErrors.provinceCode ? "alert" : undefined}>{fieldErrors.provinceCode ?? ""}</small></label>
                <label className="checkout-field"><span>Phường/Xã <b>*</b></span><LocationCombobox ariaLabel="Phường/Xã" placeholder="Chọn Phường/Xã" disabled={!selectedProvince} options={(selectedProvince?.wards ?? []).map((entry) => ({ value: entry.wardCode, label: entry.wardName }))} value={address.wardCode} onChange={updateWard} /><small className="field-error-slot" role={fieldErrors.wardCode ? "alert" : undefined}>{fieldErrors.wardCode ?? ""}</small></label>
                <label className="checkout-field full"><span>Địa chỉ cụ thể <b>*</b></span><input value={address.addressLine} onChange={(event) => { const value = event.currentTarget.value; setSelectedAddressId(""); setAddress((current) => ({ ...current, addressLine: value })); setQuote(null); }} /><small className="field-error-slot" role={fieldErrors.addressLine ? "alert" : undefined}>{fieldErrors.addressLine ?? ""}</small></label>
              </div>
            </div>
          </section>

          <section className="checkout-panel" aria-labelledby="payment-title">
            <header><span>2</span><h2 id="payment-title">Phương thức thanh toán</h2></header>
            <div className="checkout-options">
              {(!guest || guestVietQR) ? <label className={`checkout-option payment ${paymentMethod === "VIETQR" ? "selected" : ""}`}><input type="radio" name="payment" checked={paymentMethod === "VIETQR"} onChange={() => { setPaymentMethod("VIETQR"); setQuote(null); }} /><span><strong>Chuyển khoản VietQR</strong><small>Thông tin chuyển khoản hiển thị sau khi đặt hàng.</small></span></label> : null}
              {(guest ? guestCOD : MVP_FEATURE_GATES.cod) ? <label className={`checkout-option payment ${paymentMethod === "COD" ? "selected" : ""}`}><input type="radio" name="payment" checked={paymentMethod === "COD"} onChange={() => { setPaymentMethod("COD"); setQuote(null); }} /><span><strong>Thanh toán khi nhận hàng (COD)</strong><small>Chỉ hiển thị khi capability COD đã được nghiệm thu.</small></span></label> : null}
            </div>
          </section>
        </div>

        <aside className="checkout-summary" aria-labelledby="checkout-summary-title">
          <div className="checkout-summary-heading"><div><h2 id="checkout-summary-title">Đơn hàng của bạn</h2></div><span>{quote ? quote.items.reduce((total, item) => total + item.quantity, 0) : preparation.itemCount} sản phẩm</span></div>
          <div className="checkout-summary-lines">{quote ? quote.items.map((item, index) => {
            const cartItem = preparation.items.find((candidate) => candidate.skuId === item.skuCode);
            const lineTotal = item.unitPriceVnd === undefined ? undefined : item.unitPriceVnd * item.quantity;
            return <article key={`${item.skuCode}-${index}`}><div className="checkout-summary-image">{cartItem ? <ProductImage src={cartItem.imageUrl} alt={cartItem.imageAlt} fill sizes="64px" loading={index < 2 ? "eager" : "lazy"} /> : <span className="gh-emblem" aria-hidden="true" />}</div><div><strong>{item.productName}</strong><small>{cartItem && cartItem.skuLabel !== item.skuCode ? `${cartItem.skuLabel} · ` : ""}×{item.quantity}</small></div><b>{lineTotal === undefined ? "Đang tính" : VND.format(lineTotal)}</b></article>;
          }) : preparation.items.map((item, index) => <article key={item.itemId}><div className="checkout-summary-image"><ProductImage src={item.imageUrl} alt={item.imageAlt} fill sizes="64px" loading={index < 2 ? "eager" : "lazy"} /></div><div><strong>{item.productName}</strong><small>{item.skuLabel !== item.skuId ? `${item.skuLabel} · ` : ""}×{item.quantity}</small></div><b>{preparation.pricingComplete ? VND.format(item.lineSubtotalVnd) : "Đang tính"}</b></article>)}</div>
          {canUseVoucher ? (
            <section className="checkout-voucher">
              <div><label htmlFor="checkout-voucher-code"><strong>Mã ưu đãi</strong></label><small>Được backend xét khi tạo quote</small></div>
              <div className="checkout-voucher-entry">
                <input
                  id="checkout-voucher-code"
                  ref={voucherInput}
                  value={voucherCode}
                  onChange={(event) => updateVoucher(event.currentTarget.value)}
                  aria-invalid={Boolean(fieldErrors.voucherCode)}
                  aria-describedby="checkout-voucher-error"
                  placeholder="Nhập mã voucher"
                />
                {voucherCode ? (
                  <button type="button" onClick={() => { updateVoucher(""); voucherInput.current?.focus(); }}>Xóa mã</button>
                ) : null}
              </div>
              <p id="checkout-voucher-error" className="checkout-field-error field-error-slot" role={fieldErrors.voucherCode ? "alert" : undefined}>
                {fieldErrors.voucherCode ?? ""}
              </p>
            </section>
          ) : null}
          <dl className="checkout-totals"><div><dt>Tạm tính</dt><dd>{quote ? VND.format(quote.subtotalVnd) : preparation.pricingComplete ? VND.format(preparation.subtotalVnd) : "Đang tính"}</dd></div><div><dt>Phí vận chuyển</dt><dd>{quote ? VND.format(quote.shippingFeeVnd) : quoting ? "Đang tính" : "Chờ thông tin giao hàng"}</dd></div>{quote && quote.merchandiseDiscountVnd + quote.shippingDiscountVnd > 0 ? <div><dt>Ưu đãi {quote.voucherCode}</dt><dd>−{VND.format(quote.merchandiseDiscountVnd + quote.shippingDiscountVnd)}</dd></div> : null}<div className="grand-total"><dt><strong>Tổng thanh toán</strong><small>{quote ? `Giá có hiệu lực đến ${new Date(quote.expiresAt).toLocaleString("vi-VN")}` : quoting ? "Đang tính tổng tiền" : quoteError ? "Chưa thể tính tổng tiền" : "Nhập đủ thông tin giao hàng để tính tiền"}</small></dt><dd>{quote ? VND.format(quote.totalVnd) : "—"}</dd></div></dl>
          {quoting ? <p className="cart-checkout-note" role="status">Đang kiểm tra giá và phí giao hàng…</p> : null}
          {!quoting && !quote && !quoteError && !loading && preparation ? <p className="cart-checkout-note" role="status">Điền họ tên, số điện thoại và địa chỉ nhận hàng để hệ thống tính phí vận chuyển và tổng thanh toán.</p> : null}
          {quoteError ? <div className="checkout-submit-error" role="alert">{quoteError}</div> : null}
          {needsQuote || (quoteError && !quote) ? <button className="secondary-button" type="button" onClick={refreshQuote}>Báo giá lại</button> : null}
          <button className="checkout-confirm-button" type="button" disabled={quoting || !quote || needsQuote} onClick={confirmCheckout}>{quote ? "Đặt hàng" : quoting ? "Đang tính tổng tiền..." : quoteError ? "Chưa thể tính tổng tiền" : "Nhập đủ thông tin giao hàng"}</button>
          <p className="checkout-legal">Bạn sẽ đặt tất cả sản phẩm trong giỏ. Nếu chưa thấy xác nhận, hãy kiểm tra trạng thái trước khi đặt lại.</p>
        </aside>
      </div>
    </main>
  );
}
