"""東京、Linux・公開IPv4、S3 Standard。料金と試算条件は docs/lightsail.md 参照。"""
from decimal import Decimal as D, ROUND_HALF_UP

def estimate(bundle, days, photos, dump, writes, reads, fx=D(150)):
    storage = (photos + dump * days) * D("0.025")
    requests = writes * D("0.0047") / 1000 + reads * D("0.0037") / 10000
    usd = D(bundle) + storage + requests
    yen = (usd * fx * D("1.10")).quantize(D("1"), rounding=ROUND_HALF_UP)
    return usd, yen

if __name__ == "__main__":
    usd, yen = estimate(7, 3, 0, D("5.1"), 130, 1000)
    print(f"Current: 1 GB  3 days  photos in dump  USD {usd:.5f}  JPY {yen}")
    for memory, bundle in (("0.5", 5), ("1", 7), ("2", 12)):
        for days in (0, 7, 30):
            conditions = (D(5), D("0.1"), 130, 1000) if days else (0, 0, 0, 0)
            usd, yen = estimate(bundle, days, *conditions)
            print(f"{memory} GB  {days:2} days  USD {usd:.5f}  JPY {yen}")
    # 1GBで追加のDBダンプと管理情報を毎日1組、30日分書き込み・読み戻す。
    for days in (7, 30):
        usd, yen = estimate(7, days, D(5), D("0.2"), 190, 1060)
        print(f"1 GB  {days:2} days  twice daily  USD {usd:.5f}  JPY {yen}")
    # 写真を含むダンプを世代ごとに保存する場合。写真の別置き容量は加算しない。
    for bundle in (7, 12):
        for days in (7, 30):
            usd, yen = estimate(bundle, days, 0, D("5.1"), 130, 1000)
            print(f"USD {bundle}  {days:2} days  photos in dump  USD {usd:.5f}  JPY {yen}")
            usd, yen = estimate(bundle, days, 0, D("10.2"), 190, 1060)
            print(f"USD {bundle}  {days:2} days  photos in dump twice daily  USD {usd:.5f}  JPY {yen}")
