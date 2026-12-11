# পরিভাষা (Glossary)

| বাংলা | English | কোড / টীকা |
|---|---|---|
| অ্যাকাউন্ট | Account | `accounts` |
| নগদ ক্যাশ | Cash | `type = cash` |
| মোবাইল ব্যাংকিং | Mobile banking | `type = mobile` (বিকাশ/নগদ/রকেট/উপায়) |
| ব্যাংক অ্যাকাউন্ট | Bank account | `type = bank` |
| কার্ড | Card | `type = card`; নেতিবাচক ব্যালেন্স = বকেয়া |
| লেনদেন | Transaction | `transactions` |
| আয় | Income | `kind = income` |
| ব্যয় | Expense | `kind = expense` |
| স্থানান্তর | Transfer | `kind = transfer` |
| সমন্বয় | Adjustment / Reconcile | `kind = adjustment` |
| ক্যাটাগরি | Category | `categories` |
| ব্যক্তি | Person / Party | `people` |
| ধার | Loan | `loans` |
| পাওনা | Receivable | `direction = receivable` (আমি পাবো) |
| দেনা | Payable | `direction = payable` (আমি দেবো) |
| পরিশোধ | Repayment | `loan_payments`, `kind = loan_repayment_*` |
| কিস্তি | Installment | `loan_installments` |
| বাকি | Outstanding / Remaining | `principal − paid` |
| মেয়াদোত্তীর্ণ | Overdue | `due_date < today` এবং unpaid |
| মাফ / বাদ দেওয়া | Write-off | `status = written_off` |
| বাজেট | Budget | `budgets` |
| সঞ্চয়ের লক্ষ্য | Savings goal | `goals` |
| জমানো (লক্ষ্যে) | Goal contribution / earmark | `goal_contributions` |
| রিমাইন্ডার | Reminder | derive হয়, আলাদা টেবিল নয় |
| বিল | Bill | `bills` |
| ব্যালেন্স | Balance | ledger থেকে গণনা, `accounts`-এ সংরক্ষিত নয় |
| উপলব্ধ ব্যালেন্স | Available balance | balance − goal earmarks |
| মোট ব্যালেন্স | Total balance | সব সক্রিয় অ্যাকাউন্টের যোগফল |
| লেজার | Ledger | `app/internal/ledger`, `transactions` |
| সার্ভিস | Service | যেমন Finance Management (`services/`) |
| মডিউল | Module | `accounts`, `transactions`, `loans` ইত্যাদি |
| সার্ভিস ম্যানিফেস্ট | Service manifest | নাম, আইকন, মেনু, default route |
| আবর্জনা | Trash | `deleted_at`, ৩০ দিন |
| ব্যাকআপ | Backup | `backups/Daystack-YYYY-MM-DD.db` |
| পুনরুদ্ধার | Restore | ব্যাকআপ ফাইল থেকে ডেটা ফেরানো |
| হাইব্রিড মোড | Hybrid mode | লোকাল মূল ডেটা + ঐচ্ছিক সার্ভার সিঙ্ক |
| পয়সা | Poisha | টাকার ১/১০০; DB-তে integer |
| লাখ-কোটি গ্রুপিং | South Asian digit grouping | `৳ ১,০০,০০০` |
| ওয়েবঅ্যাপ | Wails | Go + web frontend ডেস্কটপ ফ্রেমওয়ার্ক |
| বাইন্ডিং | Wails Binding | React → Go ফাংশন কল |
| মাইগ্রেশন | Migration | ভার্সনেড DB স্কিমা পরিবর্তন |
