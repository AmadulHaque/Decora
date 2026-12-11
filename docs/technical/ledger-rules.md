# হিসাবের নিয়ম, রিপোর্ট ও এক্সপোর্ট

এই ফাইলের নিয়মগুলো **আর্কিটেকচারের অংশ** — UI বদলালেও এগুলো বদলাবে না। কোনো ফিচার যোগ করার আগে এখানকার ইনভ্যারিয়েন্ট ভাঙছে কি না দেখুন।

## ১. মৌলিক ইনভ্যারিয়েন্ট

1. **প্রতিটি টাকা চলাচলের একটি `transactions` সারি থাকবে** — ব্যালেন্স কখনো সরাসরি `accounts`-এ লেখা হবে না।
2. `amount` সর্বদা ধনাত্মক; দিক `kind` (ও `adjustment`-এ `direction`) থেকে আসে।
3. `deleted_at IS NULL` সারি ছাড়া কোনো হিসাবে কিছু ঢোকে না।
4. ধার ও পরিশোধ **আয়-ব্যয় নয়** — লেজারে আছে, কিন্তু P&L রিপোর্টে নেই।
5. স্থানান্তর **আয়-ব্যয় নয়**, শুধু দুটি অ্যাকাউন্টের মধ্যে।
6. সমন্বয় (`adjustment`) কোনো ক্যাটাগরির আয়/ব্যয়ে মেশানো যাবে না।

## ২. ব্যালেন্স

```
balance(account) =
  opening_balance
+ Σ income(account)
+ Σ loan_in(account)
+ Σ loan_repayment_in(account)
− Σ expense(account)
− Σ loan_out(account)
− Σ loan_repayment_out(account)
− Σ transfer_out(account)
+ Σ transfer_in(account)
± Σ adjustment(account, direction)
```

- `opening_balance` ঋণাত্মক হতে পারে (ক্রেডিট কার্ডের বকেয়া)।
- ড্যাশবোর্ডের **মোট ব্যালেন্স** = সব non-archived অ্যাকাউন্টের `balance`-এর যোগফল।
- **Available ব্যালেন্স** = `balance − goal allocations` (লক্ষ্যে earmark করা টাকা বাদ)।
- ভবিষ্যৎ তারিখের লেনদেন ব্যালেন্সে ধরা হবে না — `date <= আজ` শর্ত সব ব্যালেন্স কলে।

## ৩. মাসিক আয়, ব্যয়, সঞ্চয়

নির্বাচিত সময় `[start, end]`-এর জন্য:

```
income  = Σ transactions(kind='income',  deleted_at IS NULL, date ∈ [start,end])
expense = Σ transactions(kind='expense', deleted_at IS NULL, date ∈ [start,end])
savings = income − expense
savings_rate = income > 0 ? savings / income × 100 : 0
```

- `transfer`, `adjustment`, `loan_*` কোনোভাবেই এখানে যোগ হবে না।
- ধার থেকে পাওয়া বা শোধ করা টাকা ব্যালেন্স বাড়ায়/কমায়, কিন্তু `income`/`expense` নয়।
- গত মাসের তুলনা: একই হিসাব আগের ক্যালেন্ডার মাসে চালিয়ে শতাংশ পরিবর্তন।

## ৪. পাওনা ও দেনা

একটি ধারের জন্য:

```
paid(loan)      = Σ loan_payments(amount, deleted_at IS NULL)
remaining(loan) = principal − paid          // negative হলে ০ ধরুন
```

- `written_off` হলে `remaining = 0` হিসেবে রিপোর্টে দেখাবে, তবে ইতিহাসে `written_off` অবস্থা থাকবে।
- **মোট পাওনা** = Σ `remaining` যেখানে `direction='receivable'` এবং `status <> 'written_off'`।
- **মোট দেনা** = Σ `remaining` যেখানে `direction='payable'`।
- **এক ব্যক্তির নেট**:

```
net(person) = Σ remaining(receivable, person) − Σ remaining(payable, person)
```

`net > 0` ⇒ সে আপনার কাছে পাওনা; `net < 0` ⇒ আপনি তার কাছে ঋণী। বিস্তারিত ইতিহাস দুই দিকের আলাদা থাকবে।

## ৫. কিস্তির বরাদ্দ (FIFO)

পরিশোধ কোনো নির্দিষ্ট কিস্তিতে বাঁধা নয়। প্রতিবার পেমেন্টে:

1. কিস্তিগুলো `seq` ক্রমে সাজান।
2. পরিশোধের টাকা আগের কিস্তি থেকে শুরু করে বরাদ্দ করুন।
3. একটি কিস্তি পূর্ণ হলে টিক, আংশিক হলে আংশিক।

```
allocate(payment):
  remaining = payment.amount
  for inst in installments(order by seq):
     if remaining <= 0: break
     applied = min(inst.amount - inst.paid, remaining)
     inst.paid += applied
     remaining -= applied
```

`inst.paid` সঞ্চিত না রেখে পেমেন্টের যোগফল দিয়েও derive করা যায়; MVP-তে ভিউ/কোয়েরিতে derive করুন।

## ৬. বাজেট

```
spent(budget) =
  Σ expense transactions
  where category_id = budget.category_id (বা সব, যদি NULL)
    and date between budget period boundaries
    and deleted_at IS NULL

progress = spent / limit_amount × 100
```

- `progress ≥ 80%` ⇒ **সতর্কতা** (হলুদ)।
- `progress > 100%` ⇒ **সীমা অতিক্রান্ত** (লাল)।
- পিরিয়ড নির্ধারণ:
  - `monthly` — চলতি ক্যালেন্ডার মাস
  - `weekly` — সপ্তাহ শুরু **শনিবার** (বাংলাদেশি কর্মসপ্তাহ), সেটিংসে বদলানো যাবে
  - `custom` / `event` — `start_date` থেকে `end_date`
  - `yearly` — ক্যালেন্ডার বছর
- `end_date` পেরোলে `event` বাজেট নিজে নিজে `is_active = 0` হবে; বাকিগুলো পরের পিরিয়ডে নতুন করে হিসাব হবে।

## ৭. সঞ্চয়ের লক্ষ্য

```
saved(goal)        = Σ goal_contributions(amount, deleted_at IS NULL)
remaining(goal)    = max(target_amount − saved, 0)
progress           = saved / target_amount
eta                = remaining > 0 && monthly_contribution > 0
                     ? today + ceil(remaining / monthly_contribution) months
                     : null
```

- Contribution কোনো `transactions` সারি তৈরি করে না — শুধু earmark।
- `available(account) = balance(account) − Σ active goal contributions(account)`।
- মোট ব্যালেন্স অপরিবর্তিত থাকে।
- জরুরি তহবিলের পরামর্শ = গত ৩ মাসের গড় `expense` × ৩।

## ৮. রিমাইন্ডার

রিমাইন্ডার হাতে তৈরি হয় না; প্রতিবার খোলার সময় derive হয়:

```
bill_due(bill) =
  next_due_date(bill) ∈ [আজ, আজ + reminder_days_before]
  এবং last_paid_at নেই বা last_paid_at < এই পিরিয়ডের due_date

installment_due(inst) =
  inst unpaid এবং inst.due_date ≤ আজ + ৩ দিন

overdue = due_date < আজ এবং এখনো paid নয়
```

`next_due_date`:

- `monthly`, `due_day = D` — চলতি মাসে `D` (মাসে `D` না থাকলে মাসের শেষ দিন); যদি ওই তারিখ পেরিয়ে গিয়ে `last_paid_at` থাকে, পরের মাস।
- `weekly`, `due_day = N` — সপ্তাহের Nতম দিন।
- `once` — `due_date`।

**Done অ্যাকশন (একটাই ডেটা লেখা):**

1. `bills.last_paid_at = আজ`
2. `transactions(kind='expense', account_id=bill.account_id, category_id=bill.category_id, amount=bill.amount)` তৈরি
3. দুই কাজ এক ট্রানজেকশনে — ব্যর্থ হলে কোনোটাই হবে না।

## ৯. তারিখ ও সময়

- লেনদেনের `date` = **স্থানীয় তারিখ** `YYYY-MM-DD`। সময় অঞ্চল বদলালেও লেনদেনের তারিখ বদলাবে না।
- `created_at`/`updated_at` = UTC ISO-8601।
- “আজ” নির্ধারণে সিস্টেম লোকাল টাইমজোন; রাত ১২টার পর নতুন দিন।
- মাসের শেষ দিনের নিয়ম: `due_day = 31` এবং ফেব্রুয়ারি ⇒ ২৮/২৯ তারিখে due।

## ১০. সংখ্যা ও মুদ্রা ফরম্যাটিং

| নিয়ম | উদাহরণ |
|---|---|
| মুদ্রা চিহ্ন | `৳` |
| বাংলাদেশি গ্রুপিং (লাখ-কোটি) | `৳ ১,০০,০০০` · `৳ ১২,৫০০` · `৳ ৮৪,৫০০` |
| দশমিক | সাধারণত নেই; প্রয়োজনে ২ ঘর (পয়সা) |
| বাংলা সংখ্যা | `১২৩৪৫` |
| ইংরেজি সংখ্যা | `12345` |
| ঋণাত্মক | `−৳ ২,০০০` (মাইনাস চিহ্ন সংখ্যার আগে) |

গ্রুপিং অ্যালগরিদম: শেষ ৩ ডিজিট আলাদা, তার বামের অংশ ২ ডিজিট করে (`##,##,###`)।

`formatMoney(amountInPoisha, {numerals, showSign})` — সব UI শুধু এই ফাংশন ব্যবহার করবে।

## ১১. রিপোর্ট ডেফিনিশন

### মাসিক সারসংক্ষেপ

| লাইন | উৎস |
|---|---|
| মোট আয় | Σ `income` (ক্যাটাগরি ধরে) |
| মোট ব্যয় | Σ `expense` (ক্যাটাগরি ধরে) |
| সঞ্চয় | আয় − ব্যয় |
| সঞ্চয়ের হার | সঞ্চয় / আয় |
| অ্যাকাউন্টের শেষ ব্যালেন্স | প্রতিটি অ্যাকাউন্টে মাসের শেষ দিন পর্যন্ত ব্যালেন্স |
| ধার সারসংক্ষেপ | এ মাসে নতুন পাওনা, নতুন দেনা, মোট পরিশোধ (আয়-ব্যয়ের সঙ্গে মেশানো নয়) |

### বার্ষিক প্যাকেজ

- বার্ষিক আয় (উৎস ধরে, মাস অনুযায়ী)
- বার্ষিক ব্যয় (ক্যাটাগরি ধরে, মাস অনুযায়ী)
- অ্যাকাউন্ট ব্যালেন্স (বছরের শেষ দিন)
- ১২ মাসের তুলনা (আয়, ব্যয়, সঞ্চয়)
- পুরো বছরের লেনদেন তালিকা
- ট্যাক্স/অডিট নোট: ধার ও সমন্বয় আলাদা শিটে

“বছর” ব্যবহারকারীর বেছে নেওয়া `[start, end]` — ক্যালেন্ডার বছর ডিফল্ট।

### ব্যক্তির বিবরণী (Statement)

এক ব্যক্তির সব `loans` + `loan_payments` কালানুক্রমে:

| তারিখ | বিবরণ | ধার দেওয়া | ফেরত পাওয়া | বাকি |
|---|---|---|---|---|
| ০৫ জানু ২০২৬ | ধার (বিকাশ) | ৳ ৫,০০০ | — | ৳ ৫,০০০ |
| ২০ জানু ২০২৬ | আংশিক পরিশোধ (নগদ) | — | ৳ ২,০০০ | ৳ ৩,০০০ |

স্টেটমেন্টে ব্যক্তির নাম, ফোন, প্রিন্টের তারিখ ও মোট অবস্থা থাকবে।

## ১২. এক্সপোর্ট স্পেসিফিকেশন

### CSV/Excel

- এনকোডিং **UTF-8 BOM** (Excel-এ বাংলা ঠিক দেখানোর জন্য)।
- প্রথম লাইনে হেডার, বাংলা ও ইংরেজি দুই ভাষায় কলাম নাম (সেটিংস অনুযায়ী)।
- তারিখ `YYYY-MM-DD`, টাকা দুই দশমিক ছাড়া পূর্ণ সংখ্যা (টাকা, পয়সা নয়)।
- ফাইল নাম: `daystack-transactions-2026-01.csv`, `daystack-statement-rafiq-2026-01-31.csv`।

### লেনদেন শিটের কলাম

`date, kind, category, account, to_account, person, amount, note`

### PDF

- A4, বাংলা ফন্ট এমবেডেড (Noto Sans Bengali)।
- হেডারে অ্যাপের নাম, রিপোর্টের নাম, সময়সীমা; ফুটারে পৃষ্ঠা নম্বর ও তৈরির তারিখ।
- টাকার অঙ্ক ডানে সারিবদ্ধ; মোট সারি মোটা হরক।
- ব্যক্তির স্টেটমেন্টে “এই বিবরণীটি অ্যাপের নিজের লেখা এন্ট্রির ভিত্তিতে তৈরি” নোট।

## ১৩. ট্র্যাশ ও পার্জ

- `deleted_at` সেট করা সারি সব হিসাব ও রিপোর্ট থেকে বাদ।
- ৩০ দিনের মধ্যে restore ⇒ `deleted_at = NULL`, ব্যালেন্স নিজে নিজে ঠিক।
- পার্জ: প্রতিদিন অ্যাপ চালু হলে `deleted_at < now − 30 days` স্থায়ীভাবে মুছে ফেলা হবে; নিজ নিজ FK-তে `ON DELETE CASCADE` সতর্কতার সঙ্গে (লোন পেমেন্ট → ট্রানজেকশন)।

## ১৪. উদাহরণ — ধার দিয়ে বাজেট প্রভাবিত হয় না

| ধাপ | লেনদেন | ব্যালেন্স | মাসের ব্যয় |
|---|---|---|---|
| শুরু | — | ৳ ২০,০০০ | ৳ ০ |
| রফিককে ৳ ৫,০০০ ধার (বিকাশ) | `loan_out` | ৳ ১৫,০০০ | ৳ ০ |
| বাজারে ৳ ৪৫০ | `expense` | ৳ ১৪,৫৫০ | ৳ ৪৫০ |
| রফিক ৳ ২,০০০ ফেরত দিল (নগদ) | `loan_repayment_in` | ৳ ১৬,৫৫০ | ৳ ৪৫০ |

মোট পাওনা এখন ৳ ৩,০০০। মাসের ব্যয় শুধু ৳ ৪৫০।
