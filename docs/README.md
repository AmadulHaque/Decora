# Decora — ডকুমেন্টেশন

**পার্সোনাল ফিন্যান্স ম্যানেজমেন্ট ডেস্কটপ অ্যাপ** · সংস্করণ ১.১ · ডিসেম্বর ২০২৬

একটি সহজ, অফলাইন-ফার্স্ট ডেস্কটপ অ্যাপ যেখানে প্রতিদিনের টাকার হিসাব — আয়, ব্যয়, ধার-দেনা, বাজেট, সঞ্চয় — এক জায়গায় থাকে। প্রতিটি এন্ট্রি দিতে ১০ সেকেন্ড, আর যেকোনো প্রশ্নের উত্তর (টাকা কোথায় আছে, কোথায় গেল, কে কত পাবে) এক ক্লিকে।

> **নাম সম্পর্কে:** অ্যাপের নাম **“Decora”** (পূর্বে Daystack)। ব্র্যান্ড নাম সেটিংসে ব্যবহারকারীর পছন্দমতো বদলানো যায়; পুরোনো ডাটা ও keychain এন্ট্রি প্রথম চালুতে নিরাপদে migrate হয়। রিপোজিটরির নাম `daystack` (owner decision pending, অপরিবর্তিত)।

---

## Documentation

> **Note:** this document set predates the Serverias-style shell redesign. For the current
> feature set, architecture and honest status see the root [README](../README.md) and
> [IMPLEMENTATION.md](./IMPLEMENTATION.md). The chapters below remain as product/domain
> background: accounting rules, data model and future finance work.

### প্রোডাক্ট ডকুমেন্ট (প্রতিটি অধ্যায় আলাদা ফাইল)

| অধ্যায় | ফাইল | বিষয় |
|---|---|---|
| ১ | [01-why-this-app.md](./01-why-this-app.md) | কেন এই অ্যাপ — সমস্যা, সমাধান, পাঁচ মূল নীতি |
| ২ | [02-accounts.md](./02-accounts.md) | অ্যাকাউন্ট — টাকা কোথায় আছে |
| ৩ | [03-income-expense.md](./03-income-expense.md) | আয় ও ব্যয়, ক্যাটাগরি, দ্রুত এন্ট্রি |
| ৪ | [04-loans.md](./04-loans.md) | ধার-দেনা, আংশিক পরিশোধ, কিস্তির শিডিউল |
| ৫ | [05-budget-reminders-savings.md](./05-budget-reminders-savings.md) | বাজেট, বিল ও ধারের রিমাইন্ডার, সঞ্চয়ের লক্ষ্য, ব্যাকআপ-লক-এক্সপোর্ট |
| ৬ | [06-dashboard-reports.md](./06-dashboard-reports.md) | ড্যাশবোর্ড, রিপোর্ট ও ট্যাক্সে সাহায্য |
| ৭ | [07-screens-data-flows.md](./07-screens-data-flows.md) | ৮টি স্ক্রিন, ডেটা কাঠামো, দৈনন্দিন কাজের ধারা |
| ৮ | [08-design-layout.md](./08-design-layout.md) | ডিজাইন ভাষা ও সার্ভিস-ভিত্তিক লেআউট |
| ৯ | [09-architecture.md](./09-architecture.md) | Go + Wails + React + SQLite, মডিউলার কাঠামো |
| ১০ | [10-security-backup-roadmap.md](./10-security-backup-roadmap.md) | নিরাপত্তা, ব্যাকআপ, রোডম্যাপ, সীমা |

### ডেভেলপার রেফারেন্স

| ফাইল | বিষয় |
|---|---|
| [technical/data-model.md](./technical/data-model.md) | পূর্ণ ডেটাবেস স্কিমা, টেবিল ও ফিল্ড, সম্পর্ক |
| [technical/ledger-rules.md](./technical/ledger-rules.md) | ব্যালেন্স, রিপোর্ট, বাজেট, ধারের হিসাবের নিয়ম এবং এক্সপোর্ট স্পেসিফিকেশন |
| [TASKS.md](./TASKS.md) | ধাপে ধাপে বাস্তবায়নের কাজ, নির্ভরতা ও গ্রহণযোগ্যতার মান |
| [RELEASING.md](./RELEASING.md) | macOS রিলিজ: universal build, DMG, signing, notarization, CI |
| [glossary.md](./glossary.md) | পরিভাষা (বাংলা ↔ English ↔ কোড) |

### মূল PDF

[personal-accounting-desktop-app.pdf](./personal-accounting-desktop-app.pdf) — মূল প্রোডাক্ট ডকুমেন্ট (সংস্করণ ১.১)। এই Markdown সেটটিই তার সম্পাদিত ও সম্প্রসারিত রূপ; ডেটা মডেল ও কাজের তালিকা নতুন করে যোগ করা হয়েছে।

---

## এই ডকুমেন্টেশন কীভাবে পড়বেন

- **প্রোডাক্ট/ডিজাইন:** অধ্যায় ১–৮। এখানে ব্যবহারকারীর চোখে অ্যাপটি কেমন হবে, প্রতিটি স্ক্রিনে কী থাকবে এবং কোন নিয়ম ভাঙা যাবে না — সব আছে।
- **ডেভেলপমেন্ট:** অধ্যায় ৭ ও ৯, তারপর `technical/` ফোল্ডার ও `TASKS.md`। বাস্তবায়ন শুরু করার আগে `technical/ledger-rules.md` অবশ্যই পড়ুন — ব্যালেন্স ও রিপোর্টের সব নিয়ম ওখানেই।
- **পরিকল্পনা/অনুমোদন:** অধ্যায় ১০ (রোডম্যাপ ও সীমা) এবং `TASKS.md`-এর ধাপ তালিকা।

---

## এক নজরে

| | |
|---|---|
| **ব্যবহারকারী** | একজন ব্যক্তি — চাকরিজীবী, ফ্রিল্যান্সার, ছোট ব্যবসায়ী, শিক্ষার্থী |
| **প্ল্যাটফর্ম** | Windows 10/11 (প্রথম), পরে macOS ও Linux |
| **স্ট্যাক** | Go + Wails + React JS + SQLite |
| **অফলাইন** | সম্পূর্ণ — ইন্টারনেট ছাড়াই সব কাজ |
| **অ্যাকাউন্ট/সাইন-আপ** | লাগবে না |
| **ডেটা** | ডিফল্টে শুধু নিজের কম্পিউটারে; সার্ভার ব্যাকআপ/সিঙ্ক ঐচ্ছিক ও ডিফল্টে বন্ধ |
| **মুদ্রা** | টাকা (৳), বাংলাদেশি সংখ্যা পদ্ধতি (১,০০,০০০) |
| **ভাষা** | বাংলা প্রধান, ইংরেজি ঐচ্ছিক |
| **এন্ট্রি সময়** | একটি খরচ লিখতে ~১০ সেকেন্ড |
