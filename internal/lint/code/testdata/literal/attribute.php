<?php
namespace App\Controller;

#[Route('/api/orders')]
final class OrderController
{
    #[Column(type: 'string')]
    private string $label = 'Import the orders';

    #[Summary('Lists the open orders.')]
    public function indexAction(): void {}

    #[Summary(text: 'Shows one order.')]
    public function showAction(
        #[Description('The number of the order.')] int $number,
    ): void {}

    #[Options(['format' => 'Write the header'])]
    #[Summary(<<<EOT
        Starts the import.
        Then checks the log.
        EOT)]
    public function importAction(): void {}
}
